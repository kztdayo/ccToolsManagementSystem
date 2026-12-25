<script>
  import { onDestroy, onMount } from 'svelte'
  import * as api from '../api'
  import { ask, fail, notify } from '../notice'
  import { printPages } from '../print'
  import { stateOf, STATES } from '../util'
  import { AREAS, OBJECTS, TAGS } from '../floor1'
  import { areaAt, areaOfShelf, filterItems, filterObjects, OBJECT_TYPES, shelfOf } from '../toolSearch'
  import FloorMap from './FloorMap.svelte'
  import PlaceSelect, { savePlace } from './PlaceSelect.svelte'
  import ToolDetail from './ToolDetail.svelte'
  import PinDialog from '../PinDialog.svelte'

  // The quick buttons above the list.
  const quick = [
    { id: 'stock', number: 'text-m3-success' },
    { id: 'loaned', number: 'text-m3-primary' },
    { id: 'overdue', number: 'text-m3-error' },
    { id: 'repair', number: 'text-m3-warning' },
  ]
  const none = { query: '', area: '', category: '', tag: '', status: '' }

  let items = []
  let tools = []
  let criteria = { ...none }
  let selected = []
  let locations = {}
  let pending = 0 // tools of the machining floor still to import
  let centerPending = 0 // tools of the production list still to import
  let importing = false // the pictures take a few seconds
  let selection = null // shelf or object marked on the map
  let chosen = '' // code of the unit last picked
  let open = '' // code of the unit whose window is open
  let removing = null // { codes, what, message }: waiting for the password
  let map
  let searchBox
  let percent = 100 // size of the barcodes in the individual list
  let allQuery = '' // search of the list at the bottom
  let stop

  $: toolById = Object.fromEntries(tools.map((t) => [t.id, t]))
  $: categories = [...new Set(tools.map((t) => t.details.category).filter(Boolean))].sort((a, b) =>
    a.localeCompare(b, 'ja'),
  )
  $: shown = filterItems(items, toolById, criteria)
  $: objects = filterObjects(criteria)
  $: filtering = Object.values(criteria).some(Boolean)
  $: totals = items.reduce((sum, i) => ({ ...sum, [stateOf(i)]: (sum[stateOf(i)] || 0) + 1 }), {})
  $: openItem = items.find((i) => i.jan === open)
  $: visible = shown.map((i) => i.jan)
  $: allSelected = visible.length > 0 && visible.every((j) => selected.includes(j))
  $: chosenUnits = items.filter((i) => selected.includes(i.jan))
  // Only these can have a label.
  $: labelled = selected.filter((jan) => items.some((i) => i.jan === jan && i.hasCode))
  // The list at the bottom: a picture for each tool from its units, a search by
  // the same rules as the one on top, and how many units are in each state.
  $: pictures = Object.fromEntries(items.filter((i) => i.photo).map((i) => [i.toolId, i.photo]))
  $: found = new Set(filterItems(items, toolById, { ...none, query: allQuery }).map((i) => i.toolId))
  $: everyTool = tools.filter((t) => found.has(t.id))
  $: lending = items.reduce((all, i) => {
    const counts = (all[i.toolId] ??= {})
    counts[stateOf(i)] = (counts[stateOf(i)] || 0) + 1
    return all
  }, {})

  onMount(() => {
    load()
    stop = api.EventsOn('data-changed', load)
  })
  onDestroy(() => stop?.())

  async function load() {
    try {
      ;[items, tools, pending, centerPending] = await Promise.all([
        api.Items(),
        api.Tools(),
        api.Floor1Pending(),
        api.CenterPending(),
      ])
      locations = Object.fromEntries(tools.map((t) => [t.id, t.location]))
      // A deleted unit must not stay chosen for printing.
      selected = selected.filter((jan) => items.some((i) => i.jan === jan))
    } catch (e) {
      fail(e)
    }
  }

  function toggleAll() {
    selected = allSelected ? [] : [...visible]
  }

  // Names with their counts, short enough for a window.
  function summary(units) {
    const counts = new Map()
    for (const u of units) counts.set(u.name, (counts.get(u.name) || 0) + 1)
    const names = [...counts].map(([name, n]) => (n > 1 ? `${name}×${n}` : name))
    return names.length > 6 ? `${names.slice(0, 6).join('、')} ほか${names.length - 6}種類` : names.join('、')
  }

  // Deleting asks for the password; its window says what is about to go.
  function askRemove(units) {
    const out = units.filter((u) => u.openLoan)
    if (out.length) {
      fail(`返却されていないものがあるため削除できません（${summary(out)}）。選択から外すか、先に「手動で返却」してください`)
      return
    }
    const what = units.length > 1 ? `${units.length}個` : `${units[0].name}（${units[0].jan}）`
    const hidden = units.filter((u) => !visible.includes(u.jan)).length
    removing = {
      codes: units.map((u) => u.jan),
      what,
      message: [
        units.length > 1 ? summary(units) : '',
        hidden ? `※ このうち${hidden}個は、今の絞り込みでは表示されていません。` : '',
        '工具リストと貸出の画面から消えます。\n過去の貸出の記録は残ります。\n削除した工具は画面から元に戻せません。',
      ]
        .filter(Boolean)
        .join('\n'),
    }
  }

  // A wrong password throws, and the window stays to say so.
  async function remove(pin) {
    const { codes, what } = removing
    await api.DeleteUnits(codes, pin)
    removing = null
    open = ''
    chosen = ''
    selected = selected.filter((jan) => !codes.includes(jan))
    notify(`${what}を削除しました`)
    await load()
  }

  async function importCenter() {
    const question = `本番用の工具リスト（工具リスト.pdf）の ${centerPending}件を写真付きで取り込みます。\nまだない工具は登録してJANコードを付け、同じ名前の工具には分類と写真を付けます（今ある写真は変えません）。\n取り込みますか？`
    if (!(await ask(question))) return
    importing = true
    try {
      const added = await api.ImportCenter()
      notify(`工具リストを取り込みました（新規 ${added}件）`)
    } catch (e) {
      fail(e)
    } finally {
      importing = false
      await load()
    }
  }

  async function importFloor() {
    const question = `kougu7.html の加工フロアの工具 ${pending}件を取り込みます。\nまだない工具は1個ずつ登録してJANコードを付け、同じ名前の工具には分類と棚を付けます。\n取り込みますか？`
    if (!(await ask(question))) return
    try {
      const added = await api.ImportFloor1()
      notify(`加工フロアの工具を取り込みました（新規 ${added}件）`)
      await load()
    } catch (e) {
      fail(e)
    }
  }

  // Marks a shelf or an object, and brings it to the middle of the map.
  function show(next) {
    selection = next
    const box = next?.shelf ? shelfOf(next.shelf) : OBJECTS.find((o) => o.id === next?.object)
    if (box) map.focus(box)
  }

  // Picking a unit opens its window and marks where it is kept.
  function choose(item) {
    chosen = item.jan
    open = item.jan
    const shelf = toolById[item.toolId]?.details.shelf
    show(shelfOf(shelf) ? { shelf } : null)
  }

  function keys(event) {
    if (event.key !== '/' || /INPUT|TEXTAREA|SELECT/.test(document.activeElement?.tagName)) return
    event.preventDefault()
    searchBox.focus()
  }

  async function savePDF() {
    try {
      const path = await api.SaveLabels(labelled)
      if (path) notify(`保存しました：${path}`)
    } catch (e) {
      fail(e)
    }
  }

  // Individual printing: the chosen tools as a list on A4, at the chosen size.
  async function saveList() {
    try {
      const path = await api.SaveLabelList(labelled, Math.round(percent))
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

  async function saveLocation(tool) {
    try {
      await savePlace(tool, locations[tool.id])
      notify(`${tool.name} の置き場所を保存しました`)
      await load()
    } catch (e) {
      fail(e)
    }
  }
</script>

<svelte:window on:keydown={keys} />

{#if centerPending}
  <div class="card flex flex-wrap items-center gap-3 py-3">
    <p>本番用の工具リスト（工具リスト.pdf）のうち <strong>{centerPending}件</strong> がまだ取り込まれていません。</p>
    <button class="btn btn-filled ml-auto" disabled={importing} on:click={importCenter}>
      {importing ? '取り込み中…' : '写真付きで取り込む'}
    </button>
  </div>
{/if}

{#if pending}
  <div class="card flex flex-wrap items-center gap-3 py-3">
    <p>加工フロアの工具（kougu7.html）のうち <strong>{pending}件</strong> がまだ取り込まれていません。</p>
    <button class="btn btn-filled ml-auto" on:click={importFloor}>取り込む</button>
  </div>
{/if}

<form class="card flex flex-wrap items-center gap-x-3 gap-y-2 px-4 py-2" on:submit|preventDefault={saveList}>
  <span class="font-bold">選んだ {selected.length}件</span>
  <button type="button" class="btn btn-filled" disabled={!labelled.length} on:click={() => printOut(api.LabelPages(labelled))}>
    ラベル印刷
  </button>
  <button type="button" class="btn btn-tonal" disabled={!labelled.length} on:click={savePDF}>PDFで保存</button>
  <button type="button" class="btn btn-danger" disabled={!selected.length} on:click={() => askRemove(chosenUnits)}>
    削除
  </button>
  {#if labelled.length < selected.length}
    <span class="text-sm text-m3-on-surface-variant">コードなし{selected.length - labelled.length}件はラベルを作れません</span>
  {/if}
  <div class="ml-auto flex flex-wrap items-center gap-2">
    <h3 class="font-bold">個別印刷（A4の一覧）</h3>
    <label class="flex items-center gap-2">
      大きさ
      <input class="field w-20" type="number" min="80" max="200" step="1" required bind:value={percent} />
      %
    </label>
    <span class="text-sm text-m3-on-surface-variant">
      {percent >= 80 && percent <= 200 ? `横幅 ${((37.29 * percent) / 100).toFixed(1)}mm` : '80〜200で指定してください'}
    </span>
    <button
      type="button"
      class="btn btn-filled"
      disabled={!labelled.length}
      on:click={() => printOut(api.LabelListPages(labelled, Math.round(percent)))}
    >
      一覧を印刷
    </button>
    <button class="btn btn-tonal" disabled={!labelled.length}>一覧をPDF保存</button>
  </div>
</form>

<div class="grid gap-4 md:h-[calc(100vh-15rem)] md:min-h-[520px] md:grid-cols-[340px_1fr] md:grid-rows-1 xl:grid-cols-[400px_1fr]">
  <section class="card flex min-h-0 flex-col overflow-hidden p-0" aria-label="工具の検索と一覧">
    <div class="space-y-2 border-b border-m3-outline-variant p-3">
      <input
        class="field w-full"
        type="search"
        bind:this={searchBox}
        bind:value={criteria.query}
        placeholder="工具名・管理番号・設備・仕切り・登録番号で検索"
        aria-label="検索"
      />
      <div class="grid grid-cols-2 gap-2 text-sm">
        <select class="field min-w-0" bind:value={criteria.area} aria-label="保管エリア">
          <option value="">すべての保管エリア</option>
          {#each AREAS as a}<option value={a.id}>{a.name}</option>{/each}
        </select>
        <select class="field min-w-0" bind:value={criteria.category} aria-label="カテゴリ">
          <option value="">すべてのカテゴリ</option>
          {#each categories as c}<option value={c}>{c}</option>{/each}
        </select>
        <select class="field min-w-0" bind:value={criteria.tag} aria-label="貸出区分">
          <option value="">すべての貸出区分</option>
          {#each TAGS as tag}<option value={tag.id}>{tag.label}</option>{/each}
        </select>
        <select class="field min-w-0" bind:value={criteria.status} aria-label="ステータス">
          <option value="">すべてのステータス</option>
          {#each Object.entries(STATES) as [key, s]}<option value={key}>{s.label}</option>{/each}
        </select>
      </div>
      <div class="flex flex-wrap items-center justify-between gap-2 whitespace-nowrap text-sm">
        <label class="flex items-center gap-2">
          <input type="checkbox" checked={allSelected} on:change={toggleAll} />
          表示中をすべて選ぶ
        </label>
        <span>表示 <strong>{shown.length}</strong> / {items.length}件</span>
        <button type="button" class="font-bold text-m3-primary" on:click={() => (criteria = { ...none })}>
          条件をクリア
        </button>
      </div>
    </div>

    <div class="grid grid-cols-4 gap-1 border-b border-m3-outline-variant p-2">
      {#each quick as q}
        <button
          type="button"
          class="rounded-lg border py-1 text-center {criteria.status === q.id
            ? 'border-m3-primary bg-m3-primary-container'
            : 'border-m3-outline-variant'}"
          aria-pressed={criteria.status === q.id}
          on:click={() => (criteria.status = criteria.status === q.id ? '' : q.id)}
        >
          <span class="block font-bold tabular-nums {q.number}">{totals[q.id] || 0}</span>
          <span class="block text-xs text-m3-on-surface-variant">{STATES[q.id].label}</span>
        </button>
      {/each}
    </div>

    <ul class="min-h-[16rem] flex-1 space-y-2 overflow-y-auto p-2 md:min-h-0">
      {#each shown as item (item.jan)}
        {@const d = toolById[item.toolId]?.details ?? {}}
        {@const state = STATES[stateOf(item)]}
        {@const tag = TAGS.find((x) => x.id === d.tag)}
        <li
          class="flex items-start gap-2 rounded-xl border p-2 {chosen === item.jan
            ? 'border-m3-primary bg-m3-primary/5'
            : 'border-m3-outline-variant'} {stateOf(item) === 'overdue' ? 'border-l-4 border-l-m3-error' : ''}"
        >
          <input class="mt-1" type="checkbox" bind:group={selected} value={item.jan} aria-label="{item.name} {item.jan}" />
          <button type="button" class="flex min-w-0 flex-1 gap-2 text-left" on:click={() => choose(item)}>
            {#if item.photo}
              <img class="h-12 w-12 flex-none rounded-lg object-cover" src={item.photo} alt="" loading="lazy" />
            {/if}
            <span class="min-w-0 flex-1">
              <span class="flex items-start justify-between gap-2">
                <span class="font-bold leading-snug">{item.name}</span>
                <span class="chip text-xs {state.cls}">
                  {state.label}{#if stateOf(item) === 'overdue'}　{item.overdueDays}日{/if}
                </span>
              </span>
              {#if d.code || d.model}
                <span class="block text-xs text-m3-on-surface-variant">
                  {[d.code, d.model].filter(Boolean).join(' ／ ')}
                </span>
              {/if}
              <span class="block text-xs tabular-nums text-m3-on-surface-variant">
                JAN {item.jan}{item.hasCode ? '' : '（コードなし）'}
              </span>
              <span class="mt-1 flex flex-wrap gap-1 text-xs">
                {#if shelfOf(d.shelf)}
                  <span class="pill">{areaOfShelf(d.shelf).name}</span>
                  <span class="pill">{d.shelf}{d.tier ? ` ${d.tier}段` : ''}</span>
                {:else}
                  <span class="pill">{item.location || '棚 未設定'}</span>
                {/if}
                {#if tag}
                  <span class="pill">
                    <span class="h-2 w-2 rounded-full" style="background:{tag.color}"></span>{tag.label.split('（')[0]}
                  </span>
                {/if}
              </span>
            </span>
          </button>
        </li>
      {/each}

      {#if objects.length}
        <li class="px-1 pt-1 text-sm font-bold text-m3-on-surface-variant">マップ上の設備・備品 {objects.length}件</li>
        {#each objects as o (o.id)}
          <li>
            <button
              type="button"
              class="w-full rounded-xl border p-2 text-left {selection?.object === o.id
                ? 'border-m3-primary bg-m3-primary/5'
                : 'border-m3-outline-variant'}"
              on:click={() => show({ object: o.id })}
            >
              <span class="flex items-start justify-between gap-2">
                <span class="font-bold">{o.label}</span>
                <span class="chip bg-m3-surface-container text-xs">{OBJECT_TYPES[o.type]}</span>
              </span>
              <span class="block text-xs text-m3-on-surface-variant">
                {[areaAt(o)?.name, o.memo].filter(Boolean).join(' ／ ')}
              </span>
            </button>
          </li>
        {/each}
      {/if}

      {#if !shown.length && !objects.length}
        <li class="py-8 text-center text-m3-on-surface-variant">該当する工具・設備がありません</li>
      {/if}
    </ul>
  </section>

  <FloorMap
    bind:this={map}
    {items}
    {shown}
    {toolById}
    {filtering}
    hits={objects.map((o) => o.id)}
    {selection}
    {chosen}
    on:select={(e) => {
      chosen = ''
      selection = e.detail
    }}
    on:unit={(e) => choose(e.detail)}
  />
</div>

{#if tools.length}
  <details class="card">
    <summary class="cursor-pointer text-lg font-bold">置き場所の設定</summary>
    <ul class="mt-3 space-y-2">
      {#each tools as tool (tool.id)}
        <li>
          <form class="flex items-center gap-3" on:submit|preventDefault={() => saveLocation(tool)}>
            <span class="w-56 font-bold">{tool.name}</span>
            <PlaceSelect bind:value={locations[tool.id]} current={tool.location} label="{tool.name}の置き場所" />
            <button class="btn btn-outlined">保存</button>
          </form>
        </li>
      {/each}
    </ul>
  </details>

  <details class="card">
    <summary class="cursor-pointer text-lg font-bold">全ての工具リスト（{tools.length}種類）</summary>
    <input
      class="field mt-3 w-full max-w-md"
      type="search"
      bind:value={allQuery}
      placeholder="工具名・管理番号などで検索"
      aria-label="全ての工具リストを検索"
    />
    <table class="table mt-3">
      <thead><tr><th>写真</th><th>工具名</th><th>個数</th><th>貸出状況</th></tr></thead>
      <tbody>
        {#each everyTool as tool (tool.id)}
          <tr>
            <td class="w-36">
              {#if pictures[tool.id]}
                <img class="aspect-[4/3] w-28 rounded-lg object-cover" src={pictures[tool.id]} alt="{tool.name}の写真" loading="lazy" />
              {:else}
                <span class="grid aspect-[4/3] w-28 place-items-center rounded-lg bg-m3-surface-container text-sm text-m3-on-surface-variant">
                  写真なし
                </span>
              {/if}
            </td>
            <td class="font-bold">{tool.name}</td>
            <td class="whitespace-nowrap">{tool.total}個</td>
            <td>
              <div class="flex flex-wrap gap-1">
                {#each Object.entries(STATES) as [key, s]}
                  {#if lending[tool.id]?.[key]}
                    <span class="chip {s.cls}">{s.label} {lending[tool.id][key]}個</span>
                  {/if}
                {/each}
              </div>
            </td>
          </tr>
        {:else}
          <tr><td colspan="4">該当する工具がありません</td></tr>
        {/each}
      </tbody>
    </table>
  </details>
{/if}

{#if openItem && toolById[openItem.toolId]}
  {#key openItem.jan}
    <ToolDetail
      item={openItem}
      tool={toolById[openItem.toolId]}
      units={items.filter((i) => i.toolId === openItem.toolId)}
      {categories}
      covered={!!removing}
      on:close={() => (open = '')}
      on:changed={load}
      on:remove={(e) => askRemove(e.detail)}
      on:map={() => {
        const { shelf } = toolById[openItem.toolId].details
        open = ''
        show({ shelf })
      }}
    />
  {/key}
{/if}

{#if removing}
  <PinDialog
    title="{removing.what}を削除します。パスワードを入力してください"
    message={removing.message}
    submit={remove}
    cancellable
    on:cancel={() => (removing = null)}
  />
{/if}

<style>
  .pill {
    display: inline-flex;
    align-items: center;
    gap: 4px;
    border: 1px solid #c5c6d0;
    border-radius: 999px;
    padding: 0 8px;
    font-weight: 700;
    color: #44474f;
  }
</style>
