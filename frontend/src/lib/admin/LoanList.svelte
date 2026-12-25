<script>
  import { onDestroy, onMount } from 'svelte'
  import * as api from '../api'
  import { errorText } from '../notice'
  import { dateOnly, dateTime, daysSince, STATES } from '../util'
  import ReminderDialog from './ReminderDialog.svelte'

  // Both follow the date of borrowing, so they run opposite ways to differ.
  const ORDERS = [
    { id: 'days', label: '貸出日数が長い順', sign: 1 },
    { id: 'date', label: '貸出日が新しい順', sign: -1 },
  ]

  let loans = []
  let order = ORDERS[0]
  let error = ''
  let loaded = false
  let mailing = false // the reminder window is open
  let selected = [] // the people ticked
  let stop

  $: rows = toRows(loans).sort((a, b) => order.sign * (Date.parse(a.borrowedAt) - Date.parse(b.borrowedAt)))
  // People to remind: a unit recorded as lost is not asked for.
  $: late = [...new Set(loans.filter((l) => l.overdueDays > 0 && l.status !== 'lost').map((l) => l.userId))]
  // Someone who has brought everything back since being ticked drops out.
  $: picked = selected.filter((id) => late.includes(id))
  $: allPicked = late.length > 0 && picked.length === late.length

  const isLate = (row) => row.overdueDays > 0 && row.tools.some((t) => !t.lost)
  const toggleAll = () => (selected = allPicked ? [] : [...late])

  onMount(() => {
    load()
    stop = api.EventsOn('data-changed', load)
  })
  onDestroy(() => stop?.())

  async function load() {
    try {
      loans = await api.Loans()
      error = ''
    } catch (e) {
      loans = []
      error = errorText(e)
    }
    loaded = true
  }

  // One row for what a person took at one time: all of it has the same dates.
  function toRows(list) {
    const rows = new Map()
    for (const loan of list) {
      const key = `${loan.userId}\n${loan.borrowedAt}`
      if (!rows.has(key)) rows.set(key, { ...loan, key, days: daysSince(loan.borrowedAt), tools: new Map() })
      const row = rows.get(key)
      if (loan.remindedAt > row.remindedAt) row.remindedAt = loan.remindedAt
      const { tools } = row
      const toolKey = `${loan.toolName}\n${loan.status}`
      const tool = tools.get(toolKey) ?? { name: loan.toolName, lost: loan.status === 'lost', count: 0 }
      tool.count++
      tools.set(toolKey, tool)
    }
    return [...rows.values()].map((row) => ({ ...row, tools: [...row.tools.values()] }))
  }
</script>

<div class="flex flex-wrap items-center gap-2" role="group" aria-label="並び替え">
  <span class="font-bold">並び替え</span>
  {#each ORDERS as o (o.id)}
    <button
      class="btn {order === o ? 'btn-tonal' : 'btn-outlined'}"
      aria-pressed={order === o}
      on:click={() => (order = o)}
    >
      {o.label}
    </button>
  {/each}
  <button class="btn btn-filled ml-auto" disabled={!late.length} on:click={() => (mailing = true)}>
    {#if picked.length}
      選んだ{picked.length}人に督促メール
    {:else}
      督促メール{late.length ? `（期限超過 ${late.length}人）` : ''}
    {/if}
  </button>
</div>

<p class="text-m3-on-surface-variant">赤は期限超過です（借りた翌日から3日。日曜と、「祝日・休館日」の画面で色が付いた日は数えません）。</p>

{#if error}
  <p class="break-all rounded-lg bg-m3-error-container px-4 py-3 font-bold text-m3-on-error-container">{error}</p>
{/if}

<div class="card overflow-x-auto p-0">
  <table class="table">
    <thead>
      <tr>
        <th>
          <input type="checkbox" checked={allPicked} disabled={!late.length} on:change={toggleAll} aria-label="期限超過の人をすべて選ぶ" />
        </th>
        <th>名前</th><th>借りている工具</th><th>貸出日</th><th>貸出日数</th><th>期限</th><th>督促</th>
      </tr>
    </thead>
    <tbody>
      {#each rows as row (row.key)}
        <tr class={row.overdueDays > 0 ? 'bg-m3-error-container text-m3-on-error-container' : ''}>
          <td>
            {#if isLate(row)}
              <input type="checkbox" bind:group={selected} value={row.userId} aria-label="{row.userName}を選ぶ" />
            {/if}
          </td>
          <td class="font-bold">
            {row.userName}
            {#if row.method === 'manual'}
              <span class="chip bg-m3-warning-container text-m3-on-warning-container">手入力</span>
            {/if}
          </td>
          <td>
            {#each row.tools as tool}
              <div>
                {tool.name}{tool.count > 1 ? ` ×${tool.count}` : ''}
                {#if tool.lost}
                  <span class="chip {STATES.lost.cls}">紛失</span>
                {/if}
              </div>
            {/each}
          </td>
          <td class="whitespace-nowrap">{dateTime(row.borrowedAt)}</td>
          <td class="whitespace-nowrap">{row.days}日</td>
          <td class="whitespace-nowrap">
            {dateOnly(row.deadline)}
            {#if row.overdueDays > 0}
              <span class="chip {STATES.overdue.cls}">期限超過 {row.overdueDays}日</span>
            {/if}
          </td>
          <td class="whitespace-nowrap">
            {#if row.remindedAt}
              {dateOnly(row.remindedAt)} 送信
            {:else}
              {isLate(row) ? '未送信' : '—'}
            {/if}
          </td>
        </tr>
      {:else}
        <tr><td colspan="7">{loaded && !error ? '貸出中の人はいません' : '—'}</td></tr>
      {/each}
    </tbody>
  </table>
</div>

{#if mailing}
  <ReminderDialog
    only={picked}
    on:sent={() => {
      selected = []
      load()
    }}
    on:close={() => (mailing = false)}
  />
{/if}
