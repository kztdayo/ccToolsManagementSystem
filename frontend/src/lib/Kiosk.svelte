<script>
  import { onDestroy, onMount, tick } from 'svelte'
  import * as api from './api'
  import { errorText, fail } from './notice'
  import { dateOnly, dateTime } from './util'
  import ScanInput from './ScanInput.svelte'

  export let paused = false

  let scanner
  let page // the scrolling area
  let codeless = []
  let returnBy = '' // the date what is borrowed today is due
  let returnByTimer
  let cart = [] // units about to be lent
  let user = null
  let manual = false // the student number was typed by hand
  let studentNo = ''
  let banner = null // { kind, text, undo }
  let bannerTimer
  let returning = null // codeless tool whose return is being chosen
  let chosenLoan = 0
  let busy = false
  let queue = Promise.resolve()

  $: borrowing = cart.length > 0
  $: inCart = (toolId) => cart.filter((i) => i.toolId === toolId).length
  $: onLoan = codeless.filter((c) => c.loans.length > 0)

  onMount(() => {
    refresh()
    loadReturnBy()
    // The screen stays open past midnight, and closed days can be read anew.
    returnByTimer = setInterval(loadReturnBy, 60000)
  })
  onDestroy(() => {
    clearTimeout(bannerTimer)
    clearInterval(returnByTimer)
  })

  async function loadReturnBy() {
    try {
      returnBy = await api.ReturnBy()
    } catch (e) {
      fail(e)
    }
  }

  async function refresh() {
    try {
      codeless = await api.CodelessTools()
    } catch (e) {
      fail(e)
    }
  }

  // The messages, the borrower and the register button are at the top, and the
  // checklist may be scrolled far from them.
  function toTop() {
    page.scrollTop = 0
  }

  // Messages disappear by themselves, so names do not stay on screen.
  function show(kind, text, undo = 0) {
    toTop()
    clearTimeout(bannerTimer)
    banner = { kind, text, undo }
    bannerTimer = setTimeout(() => (banner = null), 20000)
  }

  function clearBorrow() {
    cart = []
    user = null
    manual = false
    studentNo = ''
  }

  // Scans are handled one at a time, in the order they were read.
  function enqueue(job) {
    queue = queue.then(job).catch((e) => show('error', errorText(e)))
  }

  async function scan(text) {
    toTop()
    if (!cart.length) {
      const r = await api.ScanIdle(text)
      if (r.kind === 'borrow') {
        clearBorrow()
        cart = [r.item]
        banner = null
      } else if (r.kind === 'returned') {
        show('success', `${r.loan.toolName} を返却しました`, r.loan.id)
        await refresh()
      } else {
        show(r.kind === 'blocked' ? 'warning' : 'error', r.message)
      }
      return
    }
    const r = await api.ScanBorrow(text)
    if (r.kind === 'borrow') {
      if (cart.some((i) => i.jan === r.item.jan)) {
        show('warning', 'その工具は一覧に追加済みです')
      } else {
        cart = [...cart, r.item]
        banner = null
      }
    } else if (r.kind === 'user') {
      user = r.user
      manual = false
      banner = null
    } else {
      show(r.kind === 'blocked' ? 'warning' : 'error', r.message)
    }
  }

  async function loginByNumber() {
    try {
      user = await api.LoginStudent(studentNo)
      manual = true
      studentNo = ''
      banner = null
    } catch (e) {
      show('error', errorText(e))
    }
    scanner.focus()
  }

  async function register() {
    if (!user || !cart.length || busy) return
    busy = true
    try {
      await api.Borrow(
        cart.map((i) => i.jan),
        user.id,
        manual,
      )
      show('success', `${user.name}さんに ${cart.length}点 貸し出しました`)
      clearBorrow()
      await refresh()
    } catch (e) {
      show('error', errorText(e))
    }
    busy = false
    scanner.focus()
  }

  function cancel() {
    clearBorrow()
    banner = null
    scanner.focus()
  }

  function keep(units) {
    cart = units
    if (!cart.length) clearBorrow()
  }

  function remove(jan) {
    keep(cart.filter((i) => i.jan !== jan))
    scanner.focus()
  }

  async function addUnit(tool) {
    const item = await api.PickUnit(
      tool.id,
      cart.map((i) => i.jan),
    )
    if (!cart.length) clearBorrow()
    cart = [...cart, item]
    banner = null
  }

  // The checklist gives the focus back to the reader, which a ticked box would
  // keep from it, without scrolling away from the list.
  function focusReader() {
    scanner.focus({ preventScroll: true })
  }

  // A box is ticked while the tool is in the borrow list, not as soon as it is
  // clicked, so a unit that cannot be picked leaves it empty.
  function check(tool, box) {
    const wanted = box.checked
    box.checked = inCart(tool.id) > 0
    focusReader()
    enqueue(async () => {
      if (!wanted) keep(cart.filter((i) => i.toolId !== tool.id))
      else if (!inCart(tool.id)) await addUnit(tool)
    })
  }

  function addOne(tool) {
    focusReader()
    enqueue(() => addUnit(tool))
  }

  function takeOne(tool) {
    const last = cart.findLast((i) => i.toolId === tool.id)
    keep(cart.filter((i) => i !== last))
    focusReader()
  }

  async function undo(loanId) {
    try {
      await api.UndoReturn(loanId)
      show('warning', '返却を取り消しました。貸出中のままです')
      await refresh()
    } catch (e) {
      show('error', errorText(e))
    }
    scanner.focus()
  }

  function openReturn(entry) {
    returning = entry
    chosenLoan = entry.loans.length === 1 ? entry.loans[0].id : 0
  }

  async function closeReturn() {
    returning = null
    await tick()
    scanner.focus()
  }

  async function confirmReturn() {
    const id = chosenLoan
    try {
      const loan = await api.ReturnCodeless(id)
      show('success', `${loan.toolName} を返却しました`, id)
      await refresh()
    } catch (e) {
      show('error', errorText(e))
    }
    await closeReturn()
  }

  const BANNER = {
    success: 'bg-m3-success-container text-m3-on-success-container',
    warning: 'bg-m3-warning-container text-m3-on-warning-container',
    error: 'bg-m3-error-container text-m3-on-error-container',
  }
</script>

<div class="flex h-full flex-col">
  <main bind:this={page} class="flex-1 overflow-auto p-6">
    <div class="mx-auto max-w-3xl space-y-5">
      {#if banner}
        <div class="flex items-center justify-between gap-4 rounded-2xl px-5 py-4 {BANNER[banner.kind]}" role="status">
          <p class="text-xl font-bold">{banner.text}</p>
          {#if banner.undo}
            <button class="btn btn-outlined bg-m3-surface-container-lowest" on:click={() => undo(banner.undo)}>
              取り消し
            </button>
          {/if}
        </div>
      {/if}

      {#if borrowing}
        <section class="card">
          <h2 class="mb-2 text-lg font-bold">借りる工具（{cart.length}点）</h2>
          <ul class="divide-y divide-m3-outline-variant">
            {#each cart as item (item.jan)}
              <li class="flex items-center justify-between gap-3 py-2">
                <span class="text-lg">
                  {item.name}
                  <span class="ml-2 text-sm text-m3-on-surface-variant">
                    {item.hasCode ? item.jan : 'コードなし'}
                  </span>
                  {#if item.notice}
                    <span class="mt-1 block rounded-lg bg-m3-warning-container px-2 py-1 text-sm
                      font-bold text-m3-on-warning-container">{item.notice}</span>
                  {/if}
                </span>
                <button class="btn btn-outlined" on:click={() => remove(item.jan)}>外す</button>
              </li>
            {/each}
          </ul>
        </section>
      {/if}

      <section class="card flex flex-col items-center gap-3 py-8 text-center">
        <h2 class="text-3xl font-bold">
          {#if !borrowing}
            JANコードを読んでください
          {:else if !user}
            学生証を通してください
          {:else}
            内容を確認して登録してください
          {/if}
        </h2>
        {#if returnBy}
          <p class="rounded-full bg-m3-primary-container px-5 py-2 text-lg text-m3-on-primary-container">
            今日借りると、返却期限は <strong class="text-2xl">{dateOnly(returnBy)}</strong> までです
          </p>
        {/if}
        <ScanInput
          bind:this={scanner}
          {paused}
          label={borrowing ? '学生証または工具のJANコード' : 'JANコード'}
          on:scan={(e) => enqueue(() => scan(e.detail))}
          on:empty={() => enqueue(register)}
        />
        <p class="text-m3-on-surface-variant">
          {#if borrowing}
            続けて工具のJANコードを読むと、一覧に追加できます
          {:else}
            読み取れないときは、13桁の数字を入力して Enter を押してください
          {/if}
        </p>

        {#if borrowing && user}
          <p class="text-2xl">
            利用者：<strong>{user.name}</strong>
            {#if manual}
              <span class="chip ml-2 bg-m3-warning-container text-m3-on-warning-container">手入力</span>
            {/if}
          </p>
        {/if}

        {#if borrowing}
          {#if !user}
            <form class="flex flex-wrap items-center justify-center gap-2" on:submit|preventDefault={loginByNumber}>
              <label for="student-no">学生証を忘れた場合</label>
              <input id="student-no" class="field" bind:value={studentNo} placeholder="学生番号" autocomplete="off" />
              <button class="btn btn-tonal" disabled={!studentNo.trim()}>確認</button>
            </form>
          {/if}
          <div class="mt-2 flex gap-3">
            <button class="btn btn-outlined" on:click={cancel}>中止</button>
            <button class="btn btn-filled px-10 text-lg" disabled={!user || busy} on:click={register}>
              貸出を登録
            </button>
          </div>
        {/if}
      </section>

      <section class="card">
        <h2 class="mb-3 text-lg font-bold">コードがない工具：借りる</h2>
        {#if codeless.length}
          <ul class="divide-y divide-m3-outline-variant">
            {#each codeless as c (c.tool.id)}
              {@const count = inCart(c.tool.id)}
              {@const left = c.tool.available - count}
              <li class="flex items-center gap-3 py-2">
                <label
                  class="flex min-w-0 flex-1 items-center gap-4 rounded-lg p-1 {c.tool.available > 0
                    ? 'cursor-pointer hover:bg-m3-primary/10'
                    : 'opacity-40'}"
                >
                  <input
                    type="checkbox"
                    class="h-6 w-6 shrink-0 accent-m3-primary"
                    checked={count > 0}
                    disabled={!count && c.tool.available <= 0}
                    on:change={(e) => check(c.tool, e.currentTarget)}
                  />
                  <img class="aspect-[4/3] w-28 shrink-0 rounded-lg object-cover" src={c.tool.photo} alt="" />
                  <span class="min-w-0">
                    <span class="block text-lg font-bold">{c.tool.name}</span>
                    <span class="text-m3-on-surface-variant">残り {left}個</span>
                  </span>
                </label>
                {#if count}
                  <div class="flex shrink-0 items-center gap-2">
                    <button
                      class="btn btn-outlined w-11 px-0 text-xl"
                      aria-label="{c.tool.name}を1個減らす"
                      on:click={() => takeOne(c.tool)}
                    >
                      −
                    </button>
                    <span class="min-w-[3rem] text-center text-lg font-bold">{count}個</span>
                    <button
                      class="btn btn-outlined w-11 px-0 text-xl"
                      aria-label="{c.tool.name}を1個増やす"
                      disabled={left <= 0}
                      on:click={() => addOne(c.tool)}
                    >
                      ＋
                    </button>
                  </div>
                {/if}
              </li>
            {/each}
          </ul>
        {:else}
          <p class="text-m3-on-surface-variant">
            コードがない工具は、まだありません。「新規工具追加」で「コードを貼れない」を選んで登録すると、ここに並びます。
          </p>
        {/if}
      </section>

      {#if !borrowing && onLoan.length}
        <section class="card">
          <h2 class="mb-3 text-lg font-bold">コードがない工具：返す</h2>
          <div class="grid grid-cols-[repeat(auto-fill,minmax(10rem,1fr))] gap-3">
            {#each onLoan as c (c.tool.id)}
              <button
                class="rounded-xl border border-m3-outline-variant p-2 text-left hover:bg-m3-primary/10"
                on:click={() => openReturn(c)}
              >
                <img class="mb-2 aspect-[4/3] w-full rounded-lg object-cover" src={c.tool.photo} alt="" />
                <span class="block font-bold">{c.tool.name}</span>
                <span class="chip bg-m3-primary-container text-m3-on-primary-container">
                  貸出中 {c.loans.length}個
                </span>
              </button>
            {/each}
          </div>
        </section>
      {/if}
    </div>
  </main>
</div>

{#if returning}
  <div class="fixed inset-0 z-20 grid place-items-center bg-black/40 p-4">
    <div class="card max-h-full w-full max-w-md overflow-auto" role="dialog" aria-modal="true">
      <h2 class="mb-3 text-xl font-bold">{returning.tool.name} を返す</h2>
      <img class="mb-3 max-h-48 w-full rounded-lg object-contain" src={returning.tool.photo} alt="" />
      <fieldset class="space-y-2">
        <legend class="mb-1">返す人の名前を選んでください</legend>
        {#each returning.loans as loan (loan.id)}
          <label class="flex min-h-[44px] cursor-pointer items-center gap-3 rounded-lg border border-m3-outline-variant px-3">
            <input type="radio" bind:group={chosenLoan} value={loan.id} />
            <span class="font-bold">{loan.userName}</span>
            <span class="text-sm text-m3-on-surface-variant">{dateTime(loan.borrowedAt)} に貸出</span>
          </label>
        {/each}
      </fieldset>
      <div class="mt-4 flex justify-end gap-3">
        <button class="btn btn-outlined" on:click={closeReturn}>やめる</button>
        <button class="btn btn-filled" disabled={!chosenLoan} on:click={confirmReturn}>返却する</button>
      </div>
    </div>
  </div>
{/if}
