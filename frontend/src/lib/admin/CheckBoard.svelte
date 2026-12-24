<script>
  import { onDestroy, onMount } from 'svelte'
  import * as api from '../api'
  import { ask, fail, notify } from '../notice'
  import { dateOnly, dateTime, STATES } from '../util'

  let board = null
  let counts = {}
  let shelfResult = ''
  let stop

  $: lastCheck = board?.history.find((c) => c.kind === 'auto')

  onMount(() => {
    load()
    stop = api.EventsOn('data-changed', load)
  })
  onDestroy(() => stop?.())

  async function load() {
    try {
      board = await api.CheckBoard()
    } catch (e) {
      fail(e)
    }
  }

  async function manualReturn(loan) {
    if (!(await ask(`${loan.toolName}（${loan.userName}さん）を返却済みにしますか？`))) return
    try {
      await api.ManualReturn(loan.jan)
      notify(`${loan.toolName} を返却しました`)
      await load()
    } catch (e) {
      fail(e)
    }
  }

  async function saveCounts() {
    const entered = Object.fromEntries(
      Object.entries(counts).filter(([, v]) => v !== null && v !== undefined && v !== ''),
    )
    if (!Object.keys(entered).length) return notify('実際の数を入力してください', 'error')
    try {
      const miss = await api.SaveShelfCount(entered)
      shelfResult = miss.length
        ? '合わない置き場所を記録しました：' +
          miss.map((m) => `${m.location || '未設定'}（あるはず ${m.expected}・実際 ${m.actual}）`).join('、')
        : '入力した置き場所は、すべて数が合っています'
      counts = {}
      await load()
    } catch (e) {
      fail(e)
    }
  }

  const clock = (value) => value.slice(11, 16)

  function summary(check) {
    if (check.kind === 'shelf') return `棚の数が不一致（${check.mismatches.length}か所）`
    if (check.result === 'all') return '全てあります'
    if (check.result === 'overdue') return `期限超過あり（未返却 ${check.loans.length}件）`
    return `貸出中 ${check.loans.length}件（期限内）`
  }
</script>

{#if board}
  {#each board.warnings as warning}
    <p class="rounded-xl bg-m3-warning-container px-4 py-3 text-m3-on-warning-container">注意：{warning}</p>
  {/each}
  {#if board.missingMonths.length}
    <p class="rounded-xl bg-m3-warning-container px-4 py-3 text-m3-on-warning-container">
      注意：{board.missingMonths.join('、')} の祝日・休館日がまだ登録されていません。
    </p>
  {/if}

  <section class="card">
    <h3 class="text-sm font-bold text-m3-on-surface-variant">前回の確認（毎日 9:10 と 19:20）</h3>
    {#if lastCheck}
      <p class="text-2xl font-bold {lastCheck.result === 'overdue' ? 'text-m3-error' : ''}">{summary(lastCheck)}</p>
      <p class="text-m3-on-surface-variant">
        {dateTime(lastCheck.checkedAt)} に実施
        {#if lastCheck.late}
          <span class="chip ml-2 bg-m3-warning-container text-m3-on-warning-container">
            遅れて実施（予定 {clock(lastCheck.scheduledAt)}）
          </span>
        {/if}
      </p>
    {:else}
      <p class="text-lg">まだ確認していません</p>
    {/if}
  </section>

  <section class="card">
    <h3 class="mb-2 text-lg font-bold">いま戻っていない工具</h3>
    {#if !board.loans.length}
      <p class="text-lg">全てあります</p>
    {:else}
      <table class="table">
        <thead>
          <tr><th>工具名</th><th>JANコード</th><th>借りた人</th><th>貸出日時</th><th>期限</th><th></th></tr>
        </thead>
        <tbody>
          {#each board.loans as loan (loan.id)}
            <tr class={loan.overdueDays > 0 ? 'bg-m3-error-container text-m3-on-error-container' : ''}>
              <td class="whitespace-nowrap font-bold">{loan.toolName}</td>
              <td>{loan.jan}</td>
              <td>
                {loan.userName}
                {#if loan.method === 'manual'}
                  <span class="chip bg-m3-warning-container text-m3-on-warning-container">手入力</span>
                {/if}
              </td>
              <td>{dateTime(loan.borrowedAt)}</td>
              <td>
                {dateOnly(loan.deadline)}
                {#if loan.status === 'lost'}
                  <span class="chip {STATES.lost.cls}">紛失</span>
                {/if}
                {#if loan.overdueDays > 0}
                  <span class="chip {STATES.overdue.cls}">期限超過 {loan.overdueDays}日</span>
                {/if}
              </td>
              <td><button class="btn btn-outlined" on:click={() => manualReturn(loan)}>手動で返却</button></td>
            </tr>
          {/each}
        </tbody>
      </table>
    {/if}
  </section>

  <section class="card">
    <h3 class="text-lg font-bold">棚の数を数える</h3>
    <p class="mb-2 text-m3-on-surface-variant">登録せずに持ち出された工具を見つけます。数えた数を入力してください。</p>
    {#if !board.shelves.length}
      <p>工具がまだ登録されていません</p>
    {:else}
      <table class="table">
        <thead><tr><th>置き場所</th><th>内訳</th><th>あるはずの数</th><th>実際の数</th></tr></thead>
        <tbody>
          {#each board.shelves as shelf (shelf.location)}
            <tr>
              <td class="font-bold">{shelf.location || '未設定'}</td>
              <td>{shelf.tools.map((t) => `${t.name} ${t.count}`).join('、')}</td>
              <td class="text-xl font-bold">{shelf.expected}</td>
              <td>
                <input
                  class="field w-24"
                  type="number"
                  min="0"
                  bind:value={counts[shelf.location]}
                  aria-label="{shelf.location || '未設定'}の実際の数"
                />
              </td>
            </tr>
          {/each}
        </tbody>
      </table>
      <div class="mt-3 flex items-center gap-4">
        <button class="btn btn-filled" on:click={saveCounts}>記録する</button>
        <p role="status">{shelfResult}</p>
      </div>
    {/if}
  </section>

  <details class="card">
    <summary class="cursor-pointer text-lg font-bold">確認の記録（新しい順）</summary>
    <ul class="mt-2 divide-y divide-m3-outline-variant">
      {#each board.history as check (check.id)}
        <li class="py-2">
          <p>
            {dateTime(check.checkedAt)}　<strong>{summary(check)}</strong>
            {#if check.late}<span class="text-m3-on-surface-variant">（遅れて実施）</span>{/if}
          </p>
          {#each check.loans as loan}
            <p class="pl-4 text-sm {loan.overdueDays > 0 ? 'text-m3-error' : 'text-m3-on-surface-variant'}">
              {loan.toolName} {loan.jan} / {loan.userName} / {dateTime(loan.borrowedAt)}
              {#if loan.overdueDays > 0}/ 期限超過 {loan.overdueDays}日{/if}
            </p>
          {/each}
          {#each check.mismatches as m}
            <p class="pl-4 text-sm text-m3-on-surface-variant">
              {m.location || '未設定'}：あるはず {m.expected}・実際 {m.actual}
            </p>
          {/each}
        </li>
      {/each}
    </ul>
  </details>
{/if}
