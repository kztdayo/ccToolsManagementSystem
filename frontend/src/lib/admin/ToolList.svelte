<script>
  import { onDestroy, onMount } from 'svelte'
  import * as api from '../api'
  import { ask, fail, notify } from '../notice'
  import { toPNG } from '../photo'
  import { printPages } from '../print'
  import { normalize, stateOf, STATES } from '../util'

  let items = []
  let tools = []
  let search = ''
  let filter = ''
  let selected = []
  let locations = {}
  let zoom = null // unit whose picture is shown large
  let picked = '' // new picture chosen for it, not saved yet
  let saving = false
  let percent = 100 // size of the barcodes in the individual list
  let stop

  $: word = normalize(search).toLowerCase()
  $: shown = items.filter(
    (i) =>
      (!filter || stateOf(i) === filter) &&
      (!word || i.name.toLowerCase().includes(word) || i.jan.includes(word)),
  )
  $: printable = shown.filter((i) => i.hasCode).map((i) => i.jan)
  $: allSelected = printable.length > 0 && printable.every((j) => selected.includes(j))

  onMount(() => {
    load()
    stop = api.EventsOn('data-changed', load)
  })
  onDestroy(() => stop?.())

  async function load() {
    try {
      ;[items, tools] = await Promise.all([api.Items(), api.Tools()])
      locations = Object.fromEntries(tools.map((t) => [t.id, t.location]))
    } catch (e) {
      fail(e)
    }
  }

  function toggleAll() {
    selected = allSelected ? [] : [...printable]
  }

  async function change(item, status, question) {
    if (!(await ask(`${item.name}（${item.jan}）\n${question}`))) return
    try {
      if (status === 'return') await api.ManualReturn(item.jan)
      else await api.SetItemStatus(item.jan, status)
      await load()
    } catch (e) {
      fail(e)
    }
  }

  async function print(format) {
    try {
      const path = await api.SaveLabels(selected, format)
      if (path) notify(`保存しました：${path}`)
    } catch (e) {
      fail(e)
    }
  }

  // Individual printing: the chosen tools as a list on A4, at the chosen size.
  async function saveList() {
    try {
      const path = await api.SaveLabelList(selected, Math.round(percent))
      if (path) notify(`保存しました：${path}`)
    } catch (e) {
      fail(e)
    }
  }

  // The chosen tools straight to the printer; pages is LabelPages or LabelListPages.
  async function printOut(pages) {
    try {
      printPages(await pages)
    } catch (e) {
      fail(e)
    }
  }

  function show(item) {
    zoom = item
    picked = ''
  }

  function close() {
    zoom = null
    picked = ''
  }

  async function choosePhoto(event) {
    const item = zoom
    const url = await toPNG(event.target.files[0])
    // The window may have been closed or changed while the picture was read.
    if (zoom === item) picked = url
  }

  async function savePhoto() {
    const item = zoom
    saving = true
    try {
      await api.SetToolPhoto(item.toolId, picked)
      notify(`${item.name} の写真を保存しました`)
      close()
      await load()
    } catch (e) {
      fail(e)
    }
    saving = false
  }

  async function saveLocation(tool) {
    try {
      await api.SetToolLocation(tool.id, locations[tool.id])
      notify(`${tool.name} の置き場所を保存しました`)
      await load()
    } catch (e) {
      fail(e)
    }
  }
</script>

<svelte:window on:keydown={(e) => e.key === 'Escape' && close()} />

<div class="flex flex-wrap items-center gap-3">
  <input class="field w-64" bind:value={search} placeholder="工具名・工具IDで検索" aria-label="検索" />
  <select class="field" bind:value={filter} aria-label="貸出状況で絞り込み">
    <option value="">すべての状況</option>
    {#each Object.entries(STATES) as [key, s]}
      <option value={key}>{s.label}</option>
    {/each}
  </select>
  <span class="text-m3-on-surface-variant">{shown.length}件</span>
  <div class="ml-auto flex items-center gap-2">
    <span class="text-m3-on-surface-variant">選んだ {selected.length}件のラベル：</span>
    <button class="btn btn-filled" disabled={!selected.length} on:click={() => printOut(api.LabelPages(selected))}>
      印刷
    </button>
    <button class="btn btn-tonal" disabled={!selected.length} on:click={() => print('pdf')}>PDFで保存</button>
    <button class="btn btn-tonal" disabled={!selected.length} on:click={() => print('png')}>PNGで保存</button>
  </div>
</div>

<form class="card flex flex-wrap items-center gap-3 py-3" on:submit|preventDefault={saveList}>
  <h3 class="font-bold">個別印刷（A4の一覧）</h3>
  <label class="flex items-center gap-2">
    大きさ
    <input class="field w-24" type="number" min="80" max="200" step="1" required bind:value={percent} />
    %
  </label>
  <span class="text-sm text-m3-on-surface-variant">
    {percent >= 80 && percent <= 200 ? `バーコードの横幅 ${((37.29 * percent) / 100).toFixed(1)}mm` : '80〜200で指定してください'}
  </span>
  <button
    type="button"
    class="btn btn-filled ml-auto"
    disabled={!selected.length}
    on:click={() => printOut(api.LabelListPages(selected, Math.round(percent)))}
  >
    選んだ {selected.length}件を印刷
  </button>
  <button class="btn btn-tonal" disabled={!selected.length}>PDFで保存</button>
</form>

<div class="card overflow-x-auto p-0">
  <table class="table">
    <thead>
      <tr>
        <th>
          <input type="checkbox" checked={allSelected} on:change={toggleAll} aria-label="表示中をすべて選ぶ" />
        </th>
        <th>写真</th><th>工具名</th><th>工具ID</th><th>置き場所</th><th>貸出状況</th><th>操作</th>
      </tr>
    </thead>
    <tbody>
      {#each shown as item (item.jan)}
        {@const state = STATES[stateOf(item)]}
        <tr>
          <td>
            {#if item.hasCode}
              <input type="checkbox" bind:group={selected} value={item.jan} aria-label="{item.name} {item.jan}" />
            {/if}
          </td>
          <td>
            {#if item.photo}
              <button
                class="block rounded-lg border border-m3-outline-variant"
                on:click={() => show(item)}
                aria-label="{item.name} {item.jan} の写真を大きく表示"
              >
                <img class="h-14 w-20 rounded-lg object-cover" src={item.photo} alt="" loading="lazy" />
              </button>
            {:else}
              <button
                class="btn btn-outlined whitespace-nowrap"
                on:click={() => show(item)}
                aria-label="{item.name} {item.jan} に写真を付ける"
              >
                写真を付ける
              </button>
            {/if}
          </td>
          <td class="font-bold">
            {item.name}
            {#if !item.hasCode}<span class="ml-1 text-sm font-normal text-m3-on-surface-variant">コードなし</span>{/if}
          </td>
          <td class="tabular-nums">{item.jan}</td>
          <td>{item.location || '未設定'}</td>
          <td>
            <span class="chip {state.cls}">
              {state.label}{#if stateOf(item) === 'overdue'}　{item.overdueDays}日{/if}
            </span>
          </td>
          <td>
            <div class="flex flex-wrap gap-2">
              {#if item.openLoan}
                <button class="btn btn-outlined" on:click={() => change(item, 'return', '返却済みにしますか？')}>
                  手動で返却
                </button>
              {/if}
              {#if item.status === 'stock'}
                <button class="btn btn-outlined" on:click={() => change(item, 'repair', '修理中にしますか？')}>修理中</button>
              {/if}
              {#if item.status === 'stock' || item.status === 'loaned'}
                <button class="btn btn-danger" on:click={() => change(item, 'lost', '紛失にしますか？')}>紛失</button>
              {/if}
              {#if (item.status === 'repair' || item.status === 'lost') && !item.openLoan}
                <button class="btn btn-outlined" on:click={() => change(item, 'stock', '貸出可能に戻しますか？')}>
                  在庫に戻す
                </button>
              {/if}
            </div>
          </td>
        </tr>
      {:else}
        <tr><td colspan="7">該当する工具はありません</td></tr>
      {/each}
    </tbody>
  </table>
</div>

{#if tools.length}
  <details class="card">
    <summary class="cursor-pointer text-lg font-bold">置き場所の設定</summary>
    <ul class="mt-3 space-y-2">
      {#each tools as tool (tool.id)}
        <li>
          <form class="flex items-center gap-3" on:submit|preventDefault={() => saveLocation(tool)}>
            <span class="w-56 font-bold">{tool.name}</span>
            <input class="field" bind:value={locations[tool.id]} aria-label="{tool.name}の置き場所" />
            <button class="btn btn-outlined">保存</button>
          </form>
        </li>
      {/each}
    </ul>
  </details>
{/if}

{#if zoom}
  <!-- !mt-0: the screen spaces its parts apart, which would push this overlay down. -->
  <div class="fixed inset-0 z-20 !mt-0 grid place-items-center bg-black/40 p-4" role="presentation" on:click|self={close}>
    <div class="card max-h-full w-full max-w-2xl overflow-auto" role="dialog" aria-modal="true" aria-label="{zoom.name}の写真">
      <h3 class="mb-3 text-xl font-bold">
        {zoom.name}
        <span class="ml-2 text-base font-normal tabular-nums">{zoom.jan}</span>
      </h3>
      {#if picked || zoom.photo}
        <img class="max-h-[50vh] w-full object-contain" src={picked || zoom.photo} alt="{zoom.name}の写真" />
      {:else}
        <p class="text-m3-on-surface-variant">写真はまだありません。</p>
      {/if}
      <label class="mt-4 flex flex-col gap-1">
        <span class="font-bold">{zoom.photo ? '写真を差し替える' : '写真を付ける'}</span>
        <input type="file" accept="image/jpeg,image/png" on:change={choosePhoto} />
        <span class="text-sm text-m3-on-surface-variant">
          この工具の全部（{items.filter((i) => i.toolId === zoom.toolId).length}個）に同じ写真を付けます。
        </span>
      </label>
      <div class="mt-4 flex justify-end gap-2">
        <button class="btn btn-outlined" on:click={close}>閉じる</button>
        <button class="btn btn-filled" disabled={!picked || saving} on:click={savePhoto}>保存</button>
      </div>
    </div>
  </div>
{/if}
