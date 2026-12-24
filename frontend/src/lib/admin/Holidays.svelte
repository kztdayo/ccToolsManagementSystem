<script>
  import { onMount } from 'svelte'
  import * as api from '../api'
  import { ask, fail, notify } from '../notice'
  import { dateOnly } from '../util'

  const TYPES = { holiday: '祝日', closed: '休館日' }
  const pad = (n) => String(n).padStart(2, '0')

  const now = new Date()
  let year = now.getFullYear()
  let month = now.getMonth() + 1
  let days = {} // date -> { type, name }
  let registered = false
  let dirty = false
  let picking = '' // date whose type is being chosen
  let holidayName = ''

  $: key = `${year}-${pad(month)}`
  $: cells = calendar(year, month)

  onMount(load)

  function calendar(y, m) {
    const lead = new Date(y, m - 1, 1).getDay()
    const last = new Date(y, m, 0).getDate()
    return [
      ...Array(lead).fill(null),
      ...Array.from({ length: last }, (_, i) => ({
        day: i + 1,
        date: `${y}-${pad(m)}-${pad(i + 1)}`,
        sunday: (lead + i) % 7 === 0,
      })),
    ]
  }

  async function load() {
    picking = ''
    try {
      const result = await api.HolidayMonth(`${year}-${pad(month)}`)
      registered = result.registered
      days = Object.fromEntries(result.days.map((d) => [d.date, { type: d.type, name: d.name }]))
      dirty = false
    } catch (e) {
      fail(e)
    }
  }

  async function move(step) {
    if (dirty && !(await ask('保存していない変更があります。破棄して移動しますか？'))) return
    const d = new Date(year, month - 1 + step, 1)
    year = d.getFullYear()
    month = d.getMonth() + 1
    await load()
  }

  function press(date) {
    if (days[date]) {
      delete days[date]
      days = days
      dirty = true
      picking = ''
    } else {
      picking = date
      holidayName = ''
    }
  }

  function choose(type) {
    days[picking] = { type, name: holidayName }
    days = days
    dirty = true
    picking = ''
  }

  async function save() {
    try {
      await api.SaveHolidayMonth(
        key,
        Object.entries(days).map(([date, d]) => ({ date, type: d.type, name: d.name })),
      )
      notify(`${year}年${month}月を保存しました。返却期限も計算し直しました`)
      await load()
    } catch (e) {
      fail(e)
    }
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
    {#if dirty}<span class="text-m3-warning">保存していない変更があります</span>{/if}
  </div>
  <p class="text-m3-on-surface-variant">
    日付を押して種類を選びます。もう一度押すと取り消します。日曜日は入力しなくても数えません。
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
        <button
          class="min-h-[64px] rounded-lg border p-1 {mark
            ? 'border-m3-primary bg-m3-primary-container text-m3-on-primary-container'
            : cell.sunday
              ? 'border-m3-outline-variant bg-m3-surface-container text-m3-on-surface-variant'
              : 'border-m3-outline-variant hover:bg-m3-primary/10'} {picking === cell.date
            ? 'ring-4 ring-m3-primary'
            : ''}"
          aria-pressed={!!mark}
          on:click={() => press(cell.date)}
        >
          <span class="block text-lg font-bold">{cell.day}</span>
          {#if mark}
            <span class="block text-xs">{TYPES[mark.type]}</span>
            <span class="block truncate text-xs">{mark.name}</span>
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

  <button class="btn btn-filled" on:click={save}>保存</button>
</div>
