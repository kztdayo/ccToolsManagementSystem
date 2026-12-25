<script>
  // The floor map of docs/kougu7.html. Its layout is fixed (lib/floor1.js).
  import { createEventDispatcher } from 'svelte'
  import { AREAS, FLOOR, OBJECTS, SHELVES } from '../floor1'
  import { areaAt, areaOfShelf, OBJECT_TYPES, shelfOf } from '../toolSearch'
  import { stateOf, STATES } from '../util'

  export let items = [] // every unit
  export let shown = [] // the units that match
  export let toolById = {}
  export let filtering = false
  export let hits = [] // ids of the objects that match the search
  export let selection = null // { shelf } or { object }
  export let chosen = '' // code of the chosen unit

  const dispatch = createEventDispatcher()
  const labelSize = { desk: 12, machine: 11.5, door: 11 }

  let svg
  let zoom = 1
  let middle = { x: FLOOR.width / 2, y: FLOOR.height / 2 }
  let drag = null
  let dragged = false // the press that just ended moved the map

  $: width = FLOOR.width / zoom
  $: height = FLOOR.height / zoom
  $: viewBox = `${middle.x - width / 2 - 8} ${middle.y - height / 2 - 8} ${width + 16} ${height + 16}`

  $: detailsOf = (item) => toolById[item.toolId]?.details ?? {}
  $: counts = shown.reduce((sum, item) => {
    const id = detailsOf(item).shelf
    if (id) sum[id] = (sum[id] || 0) + 1
    return sum
  }, {})
  $: areaCount = (area) => SHELVES.filter((s) => s.areaId === area.id).reduce((n, s) => n + (counts[s.id] || 0), 0)

  $: shelf = selection?.shelf ? shelfOf(selection.shelf) : null
  $: object = selection?.object ? OBJECTS.find((o) => o.id === selection.object) : null
  $: target = shelf || object

  // The units on the chosen shelf, the highest tier first.
  $: onShelf = shelf
    ? items
        .filter((i) => detailsOf(i).shelf === shelf.id)
        .sort((a, b) => detailsOf(b).tier - detailsOf(a).tier || a.name.localeCompare(b.name, 'ja'))
    : []
  $: matched = new Set(shown.map((i) => i.jan))

  $: balloon = (() => {
    if (!target) return ''
    const unit = onShelf.find((i) => i.jan === chosen)
    const text = unit
      ? `${unit.name}（${detailsOf(unit).tier || '?'}段目）`
      : shelf
        ? `${shelf.id} ${shelf.name}`
        : object.label
    return text.length > 22 ? `${text.slice(0, 21)}…` : text
  })()
  $: balloonWidth = Math.min(300, Math.max(110, balloon.length * 12.5 + 24))

  /** Brings a shelf or an object to the middle of a zoomed map. The whole floor
   *  is in view otherwise, and the pin shows where it is. */
  export function focus(box) {
    if (zoom > 1) middle = { x: box.x + box.width / 2, y: box.y + box.height / 2 }
  }

  // Scrolls the shelf's list to the chosen tool, without moving the page.
  function reveal(row, chosenRow) {
    const run = (yes) => {
      if (!yes) return
      const list = row.parentElement
      list.scrollTop += row.getBoundingClientRect().top - list.getBoundingClientRect().top
    }
    run(chosenRow)
    return { update: run }
  }

  function reset() {
    zoom = 1
    middle = { x: FLOOR.width / 2, y: FLOOR.height / 2 }
  }

  // Zooms so that the point stays where it is.
  function zoomBy(factor, at = middle) {
    const next = Math.min(3.5, Math.max(0.8, zoom * factor))
    middle = { x: at.x + ((middle.x - at.x) * zoom) / next, y: at.y + ((middle.y - at.y) * zoom) / next }
    zoom = next
  }

  function wheel(event) {
    const at = new DOMPoint(event.clientX, event.clientY).matrixTransform(svg.getScreenCTM().inverse())
    zoomBy(event.deltaY < 0 ? 1.15 : 1 / 1.15, at)
  }

  function press(event) {
    dragged = false
    drag = { x: event.clientX, y: event.clientY, from: middle }
  }

  function move(event) {
    if (!drag) return
    const dx = event.clientX - drag.x
    const dy = event.clientY - drag.y
    if (!dragged && Math.hypot(dx, dy) < 4) return
    // Held only once it is a drag: a capture from the start would take the click.
    if (!dragged) svg.setPointerCapture(event.pointerId)
    dragged = true
    const scale = svg.getScreenCTM().a
    middle = { x: drag.from.x - dx / scale, y: drag.from.y - dy / scale }
  }

  function pick(kind, id) {
    if (!dragged) dispatch('select', { [kind]: id })
  }

  function onEnter(event, kind, id) {
    if (event.key !== 'Enter' && event.key !== ' ') return
    event.preventDefault()
    dispatch('select', { [kind]: id })
  }

  // Breaks a name into lines no wider than the box, at a space if there is one;
  // half-width letters are narrower.
  function wrap(text, max, size, lines = Infinity) {
    const widthOf = (s) => [...s].reduce((n, c) => n + size * (c.charCodeAt(0) <= 0x7e ? 0.58 : 1), 0)
    const out = []
    let line = ''
    for (const ch of text) {
      if (line && widthOf(line + ch) > max) {
        const cut = line.lastIndexOf(' ')
        out.push(cut > 0 ? line.slice(0, cut) : line)
        line = cut > 0 ? line.slice(cut + 1) : ''
      }
      line += ch
    }
    if (line) out.push(line)
    if (out.length <= lines) return out
    return [...out.slice(0, lines - 1), `${out[lines - 1].slice(0, -1)}…`]
  }
</script>

<div class="relative min-h-[420px] overflow-hidden rounded-2xl border border-m3-outline-variant bg-m3-surface-container">
  <div class="pointer-events-none absolute left-3 right-3 top-2 z-10 flex flex-wrap items-center justify-between gap-2">
    <h3 class="rounded-lg bg-m3-surface-container-lowest px-3 py-1 text-sm font-bold">{FLOOR.name}</h3>
    <ul class="flex gap-3 rounded-lg bg-m3-surface-container-lowest px-3 py-1 text-xs font-bold">
      <li class="flex items-center gap-1"><span class="swatch" style="background:#0284c7"></span>該当あり</li>
      <li class="flex items-center gap-1"><span class="swatch" style="background:#f59e0b"></span>選択中</li>
      <li class="flex items-center gap-1"><span class="swatch" style="background:#ef4444"></span>注目位置</li>
    </ul>
  </div>

  <!-- svelte-ignore a11y-no-noninteractive-element-interactions -->
  <svg
    bind:this={svg}
    class="absolute inset-0 h-full w-full pt-8"
    {viewBox}
    preserveAspectRatio="xMidYMin meet"
    role="application"
    aria-label="{FLOOR.name}の地図"
    on:wheel|preventDefault|nonpassive={wheel}
    on:pointerdown={press}
    on:pointermove={move}
    on:pointerup={() => (drag = null)}
    on:pointercancel={() => (drag = null)}
  >
    <defs>
      <pattern id="floor-grid" width="40" height="40" patternUnits="userSpaceOnUse">
        <path d="M 40 0 L 0 0 0 40" fill="none" stroke="#e2e8f0" stroke-width="1" />
      </pattern>
    </defs>
    <rect width={FLOOR.width} height={FLOOR.height} rx="14" fill="#fff" stroke="#94a3b8" stroke-width="2.5" />
    <rect width={FLOOR.width} height={FLOOR.height} rx="14" fill="url(#floor-grid)" />

    {#each AREAS as area (area.id)}
      {@const count = areaCount(area)}
      <rect
        x={area.x}
        y={area.y}
        width={area.width}
        height={area.height}
        rx="10"
        fill={area.color}
        fill-opacity="0.1"
        stroke={area.color}
        stroke-width="2"
        stroke-dasharray="8 5"
      />
      <rect
        x={area.x + 10}
        y={area.y + 10}
        width={Math.min(area.width - 20, area.name.length * 14 + 28 + (count ? 34 : 0))}
        height="26"
        rx="6"
        fill={area.color}
        fill-opacity="0.92"
      />
      <text x={area.x + 20} y={area.y + 27} fill="#fff" font-size="12.5" font-weight="800">
        {area.name}{count ? `（${count}）` : ''}
      </text>
    {/each}

    {#each OBJECTS as o (o.id)}
      {@const size = labelSize[o.type] || 11.5}
      {@const lines = wrap(o.label, Math.max(24, o.width - 12), size)}
      <g
        class="object"
        class:hit={hits.includes(o.id)}
        class:selected={selection?.object === o.id}
        role="button"
        tabindex="0"
        aria-label="{o.label}（{OBJECT_TYPES[o.type]}）"
        on:click={() => pick('object', o.id)}
        on:keydown={(e) => onEnter(e, 'object', o.id)}
      >
        {#if o.type === 'door'}
          <rect
            class="base"
            x={o.x}
            y={o.y}
            width={o.width}
            height={o.height}
            rx="4"
            fill="#e0f2fe"
            stroke={o.color}
            stroke-width="2"
            stroke-dasharray="5 3"
          />
          <line
            x1={o.x + 6}
            y1={o.y + o.height - 4}
            x2={o.x + o.width - 6}
            y2={o.y + o.height - 4}
            stroke="#0284c7"
            stroke-width="3"
          />
        {:else}
          <rect
            class="base"
            x={o.x}
            y={o.y}
            width={o.width}
            height={o.height}
            rx="6"
            fill={o.color}
            stroke="#64748b"
            stroke-width="1.6"
          />
        {/if}
        <text text-anchor="middle" fill="#1e293b" font-size={size} font-weight="700">
          {#each lines as line, n}
            <tspan x={o.x + o.width / 2} y={o.y + o.height / 2 + size * 0.36 + (n - (lines.length - 1) / 2) * size * 1.24}
              >{line}</tspan
            >
          {/each}
        </text>
      </g>
    {/each}

    {#each SHELVES as s (s.id)}
      {@const count = counts[s.id] || 0}
      {@const selected = selection?.shelf === s.id}
      <g
        class="shelf"
        class:dimmed={filtering && !count && !selected}
        class:has-match={filtering && count}
        class:selected
        role="button"
        tabindex="0"
        aria-label="棚 {s.id} {s.name}（{count}件）"
        on:click={() => pick('shelf', s.id)}
        on:keydown={(e) => onEnter(e, 'shelf', s.id)}
      >
        <rect class="base" x={s.x} y={s.y} width={s.width} height={s.height} rx="7" />
        <rect x={s.x} y={s.y} width="8" height={s.height} rx="3" fill={selected ? '#d97706' : areaOfShelf(s.id).color} />
        <text x={s.x + 16} y={s.y + 24} fill="#0f172a" font-size="14" font-weight="900">{s.id}</text>
        <text fill="#334155" font-size="11" font-weight="700">
          {#each wrap(s.name, s.width - 24, 11, Math.max(1, Math.floor((s.height - 46) / 13.64))) as line, n}
            <tspan x={s.x + 16} y={s.y + 40 + n * 13.64}>{line}</tspan>
          {/each}
        </text>
        <text x={s.x + 16} y={s.y + s.height - 10} fill="#64748b" font-size="10" font-weight="700">{s.tiers}段</text>
        {#if count}
          <circle
            cx={s.x + s.width - 6}
            cy={s.y + 6}
            r="13"
            fill={selected ? '#dc2626' : '#0284c7'}
            stroke="#fff"
            stroke-width="2.5"
          />
          <text x={s.x + s.width - 6} y={s.y + 10.5} text-anchor="middle" fill="#fff" font-size="12" font-weight="900">
            {count}
          </text>
        {/if}
      </g>
    {/each}

    {#if target}
      {@const x = target.x + target.width / 2}
      <g class="marker">
        <circle class="pulse" cx={x} cy={target.y + target.height / 2} r="24" />
        <circle class="pulse late" cx={x} cy={target.y + target.height / 2} r="24" />
        <g transform="translate({x} {target.y - 6})">
          <path
            d="M0,0 C-10,-12 -14,-20 -14,-28 A14,14 0 1,1 14,-28 C14,-20 10,-12 0,0 Z"
            fill="#dc2626"
            stroke="#fff"
            stroke-width="2.5"
          />
          <circle cy="-28" r="5" fill="#fff" />
        </g>
        <g transform="translate({x} {target.y - 54})">
          <rect x={-balloonWidth / 2} y="-26" width={balloonWidth} height="28" rx="7" fill="#0f172a" stroke="#f59e0b" stroke-width="2" />
          <text y="-8" text-anchor="middle" fill="#fff" font-size="12" font-weight="800">{balloon}</text>
        </g>
      </g>
    {/if}
  </svg>

  <div class="absolute bottom-3 right-3 z-10 flex flex-col gap-1">
    <button class="control" on:click={() => zoomBy(1.22)} aria-label="拡大">＋</button>
    <button class="control" on:click={() => zoomBy(1 / 1.22)} aria-label="縮小">－</button>
    <button class="control text-xs" on:click={reset} aria-label="全体を表示">全体</button>
  </div>

  {#if target}
    <div class="card absolute bottom-3 left-3 z-10 w-80 max-w-[calc(100%-5rem)] p-3 shadow-md">
      <div class="flex items-start justify-between gap-2">
        <div>
          <p class="font-bold">{shelf ? `${shelf.id} ${shelf.name}` : object.label}</p>
          <p class="text-xs text-m3-on-surface-variant">
            {#if shelf}
              {areaOfShelf(shelf.id).name} ／ {shelf.tiers}段 ／ 登録 {onShelf.length}件
            {:else}
              {OBJECT_TYPES[object.type]} ／ {areaAt(object)?.name ?? 'エリア外'}
            {/if}
          </p>
        </div>
        <button class="px-2 font-bold" on:click={() => dispatch('select', null)} aria-label="閉じる">✕</button>
      </div>
      {#if shelf}
        <ul class="mt-2 max-h-32 space-y-1 overflow-y-auto">
          {#each onShelf as unit (unit.jan)}
            <li use:reveal={unit.jan === chosen}>
              <button
                class="flex w-full items-center justify-between gap-2 rounded-lg border px-2 py-1 text-left text-sm {unit.jan ===
                chosen
                  ? 'border-m3-warning bg-m3-warning-container'
                  : 'border-m3-outline-variant'}"
                class:opacity-50={!matched.has(unit.jan)}
                on:click={() => dispatch('unit', unit)}
              >
                <span><strong>{detailsOf(unit).tier || '?'}段</strong> {unit.name}</span>
                <span class="chip text-xs {STATES[stateOf(unit)].cls}">{STATES[stateOf(unit)].label}</span>
              </button>
            </li>
          {:else}
            <li class="text-sm text-m3-on-surface-variant">この棚に登録された工具はありません。</li>
          {/each}
        </ul>
      {:else if object.memo}
        <p class="mt-2 text-sm">メモ：{object.memo}</p>
      {/if}
    </div>
  {/if}
</div>

<style>
  svg {
    touch-action: none;
    cursor: grab;
    user-select: none;
  }
  text {
    pointer-events: none;
  }
  .swatch {
    display: inline-block;
    width: 10px;
    height: 10px;
    border-radius: 3px;
  }
  .control {
    display: grid;
    place-items: center;
    width: 40px;
    height: 40px;
    border: 1px solid #c5c6d0;
    border-radius: 8px;
    background: #fff;
    font-weight: 700;
  }
  .shelf,
  .object {
    cursor: pointer;
  }
  .shelf.dimmed {
    opacity: 0.38;
  }
  .shelf .base {
    fill: #fff;
    stroke: #334155;
    stroke-width: 2;
  }
  .shelf:hover .base {
    fill: #f0f9ff;
    stroke: #0284c7;
  }
  .shelf.has-match .base {
    fill: #f0f9ff;
    stroke: #0284c7;
    stroke-width: 2.5;
  }
  .shelf.selected .base {
    fill: #fef3c7;
    stroke: #b45309;
    stroke-width: 3;
  }
  .object.hit .base {
    stroke: #0284c7;
    stroke-width: 2.5;
  }
  .object.selected .base {
    stroke: #b45309;
    stroke-width: 3;
  }
  .marker {
    pointer-events: none;
  }
  .pulse {
    fill: none;
    stroke: #ef4444;
    transform-box: fill-box;
    transform-origin: center;
    animation: pulse 1.5s ease-out infinite;
  }
  .pulse.late {
    animation-delay: 0.55s;
  }
  @keyframes pulse {
    0% {
      transform: scale(0.85);
      opacity: 0.95;
      stroke-width: 5;
    }
    100% {
      transform: scale(1.9);
      opacity: 0;
      stroke-width: 1;
    }
  }
</style>
