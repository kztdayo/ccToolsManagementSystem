<script context="module">
  // 置き場所 is a name on the floor map: a shelf, or a desk or machine.
  import * as api from '../api'
  import { OBJECTS, SHELVES } from '../floor1'

  const others = OBJECTS.filter((o) => o.type !== 'door').map((o) => o.label)
  // Where the production list keeps its tools; these are not on the floor map.
  const rooms = [
    '保管庫・引き違いD',
    '保管庫',
    '工具棚',
    '棚掛け工具',
    '特殊工具保管庫',
    '引き違いD横ストックハウス',
    '倉庫',
    'シャッター裏',
    '工作エリア作業台',
    'ドラフター横',
    'その他',
  ]
  const names = [...SHELVES.map((s) => s.name), ...others, ...rooms]

  /** Records where a tool is kept. A shelf also puts it on that shelf of the map. */
  export async function savePlace(tool, place) {
    if (place === tool.location) return
    await api.SetToolLocation(tool.id, place)
    const shelf = SHELVES.find((s) => s.name === place)?.id ?? ''
    if (shelf !== tool.details.shelf) await api.SetToolDetails(tool.id, { ...tool.details, shelf, tier: 0 })
  }
</script>

<script>
  export let value = ''
  export let current = '' // what is recorded now; it may be a name typed before this list
  export let label = undefined // for a box with no visible label
</script>

<select class="field" bind:value on:change aria-label={label}>
  <option value="">未設定</option>
  <optgroup label="棚">
    {#each SHELVES as s}<option value={s.name}>{s.name}</option>{/each}
  </optgroup>
  <optgroup label="保管場所">
    {#each rooms as name}<option value={name}>{name}</option>{/each}
  </optgroup>
  <optgroup label="作業台・機械">
    {#each others as name}<option value={name}>{name}</option>{/each}
  </optgroup>
  {#if current && !names.includes(current)}
    <option value={current}>{current}（地図にない名前）</option>
  {/if}
</select>
