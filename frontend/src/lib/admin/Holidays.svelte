<script>
  import { onDestroy, onMount } from 'svelte'
  import * as api from '../api'
  import { fail, notify } from '../notice'
  import { dateOnly } from '../util'

  const TYPES = { holiday: '祝日', closed: '休館日' }
  const pad = (n) => String(n).padStart(2, '0')

  const now = new Date()
  let year = now.getFullYear()
  let month = now.getMonth() + 1
  let days = {} // date -> { type, name }
  let imported = {} // date -> title of the event in the university's calendar
  let registered = false
  let saving = false
  let picking = '' // date whose type is being chosen
  let holidayName = ''

  $: key = `${year}-${pad(month)}`
  $: cells = calendar(year, month)

  let stop
  onMount(() => {
    load()
    stop = api.EventsOn('data-changed', load) // the calendar is read now and then
  })
  onDestroy(() => stop?.())

  function calendar(y, m) {
    const lead = new Date(y, m - 1, 1).getDay()
    const last = new Date(y, m, 0).getDate()
    const t = new Date() // by the PC's clock, not UTC
    const today = `${t.getFullYear()}-${pad(t.getMonth() + 1)}-${pad(t.getDate())}`
    return [
      ...Array(lead).fill(null),
      ...Array.from({ length: last }, (_, i) => {
        const date = `${y}-${pad(m)}-${pad(i + 1)}`
        return { day: i + 1, date, sunday: (lead + i) % 7 === 0, today: date === today }
      }),
    ]
  }

  async function load() {
    try {
      const result = await api.HolidayMonth(`${year}-${pad(month)}`)
      registered = result.registered
      days = Object.fromEntries(result.days.map((d) => [d.date, { type: d.type, name: d.name }]))
      imported = Object.fromEntries((result.calendar || []).map((d) => [d.date, d.name]))
    } catch (e) {
      fail(e)
    }
  }

  async function move(step) {
    picking = ''
    const d = new Date(year, month - 1 + step, 1)
    year = d.getFullYear()
    month = d.getMonth() + 1
    await load()
  }

  function press(date) {
    if (saving) return
    if (days[date]) {
      const { [date]: removed, ...rest } = days
      picking = ''
      apply(rest, `${dateOnly(date)}の${TYPES[removed.type]}を取り消しました`)
    } else if (imported[date]) {
      picking = ''
      notify(`大学のカレンダーの予定「${imported[date]}」です。この画面では取り消せません`)
    } else {
      picking = date
      holidayName = ''
    }
  }

  function choose(type) {
    if (saving) return
    const date = picking
    picking = ''
    apply({ ...days, [date]: { type, name: holidayName } }, `${dateOnly(date)}を${TYPES[type]}にしました`)
  }

  // Keeps a change at once. The screen then shows what was actually stored.
  async function apply(next, done) {
    saving = true
    try {
      await api.SaveHolidayMonth(
        key,
        Object.entries(next).map(([date, d]) => ({ date, type: d.type, name: d.name })),
      )
      notify(done)
    } catch (e) {
      fail(e)
    }
    await load()
    saving = false
  }
</script>

<div class="card space-y-4">
  <div class="flex items-center gap-4">
    <button class="btn btn-outlined" on:click={() => move(-1)}>前の月</button>
    <p class="text-xl font-bold">{year}年 {month}月</p>
    <button class="btn btn-outlined" on:click={() => move(1)}>次の月</button>
    <span
      class="chip {registered
        ? 'bg-m3-success-container text-m3-on-success-container'
        : 'bg-m3-warning-container text-m3-on-warning-container'}"
    >
      {registered ? '登録済み' : '未登録'}
    </span>
  </div>
  <p class="text-m3-on-surface-variant">
    日付を押して種類を選ぶと、すぐに反映して返却期限も計算し直します。もう一度押すと取り消します。日曜日は入力しなくても数えません。
    {#if Object.keys(imported).length}「大学」の日は、大学のカレンダーから読み込んだ日です。{/if}
  </p>

  <div class="grid grid-cols-7 gap-1 text-center">
    {#each ['日', '月', '火', '水', '木', '金', '土'] as w}
      <div class="py-1 text-sm font-bold text-m3-on-surface-variant">{w}</div>
    {/each}
    {#each cells as cell}
      {#if !cell}
        <div></div>
      {:else}
        {@const mark = days[cell.date]}
        {@const university = imported[cell.date]}
        <button
          class="min-h-[64px] rounded-lg border p-1 {mark || university
            ? 'border-m3-primary bg-m3-primary-container text-m3-on-primary-container'
            : cell.sunday
              ? 'border-m3-outline-variant bg-m3-surface-container text-m3-on-surface-variant'
              : 'border-m3-outline-variant hover:bg-m3-primary/10'} {picking === cell.date
            ? 'ring-4 ring-m3-primary'
            : ''}"
          aria-pressed={!!mark}
          aria-current={cell.today ? 'date' : undefined}
          title={university ? `大学のカレンダー: ${university}` : undefined}
          on:click={() => press(cell.date)}
        >
          <span
            class="mx-auto block w-fit text-lg font-bold {cell.today
              ? 'rounded-full bg-m3-primary px-3 text-m3-on-primary'
              : ''}"
          >
            {cell.day}{#if cell.today}<span class="ml-1 text-xs">今日</span>{/if}
          </span>
          {#if mark}
            <span class="block text-xs">{TYPES[mark.type]}</span>
            <span class="block truncate text-xs">{mark.name}</span>
          {/if}
          {#if university}
            <span class="block text-xs font-bold">大学</span>
            {#if !mark}<span class="block truncate text-xs">{university}</span>{/if}
          {/if}
        </button>
      {/if}
    {/each}
  </div>

  {#if picking}
    <div class="flex flex-wrap items-center gap-3 rounded-xl bg-m3-surface-container p-3">
      <strong>{dateOnly(picking)} の種類：</strong>
      <input class="field" bind:value={holidayName} placeholder="名前（任意）" aria-label="名前" />
      {#each Object.entries(TYPES) as [type, label]}
        <button class="btn btn-tonal" on:click={() => choose(type)}>{label}</button>
      {/each}
      <button class="btn btn-outlined" on:click={() => (picking = '')}>やめる</button>
    </div>
  {/if}
</div>
