<script>
  // One unit of the tool list in a window: what it is, where it is kept, and
  // what can be changed. Recreate it for another unit ({#key}).
  import { createEventDispatcher } from 'svelte'
  import * as api from '../api'
  import { ask, fail, notify } from '../notice'
  import { toPNG } from '../photo'
  import { SHELVES, TAGS } from '../floor1'
  import { areaOfShelf, shelfOf } from '../toolSearch'
  import { stateOf, STATES } from '../util'

  export let item
  export let tool
  export let units = [] // every unit of this tool, this one included
  export let categories = []
  export let covered = false // another window is on top and takes Escape

  const dispatch = createEventDispatcher()

  let picked = '' // new picture chosen, not saved yet
  let saving = false
  let form = { ...tool.details }

  $: d = tool.details
  $: state = STATES[stateOf(item)]
  $: shelf = shelfOf(d.shelf)
  $: tag = TAGS.find((t) => t.id === d.tag)
  $: tiers = shelfOf(form.shelf)?.tiers ?? 0
  $: held = units.filter((u) => u.openLoan) // not back, so not to be deleted

  const close = () => dispatch('close')

  async function change(status, question) {
    if (!(await ask(`${item.name}（${item.jan}）\n${question}`))) return
    try {
      if (status === 'return') await api.ManualReturn(item.jan)
      else await api.SetItemStatus(item.jan, status)
      dispatch('changed')
    } catch (e) {
      fail(e)
    }
  }

  async function choosePhoto(event) {
    picked = await toPNG(event.target.files[0])
  }

  async function savePhoto() {
    saving = true
    try {
      await api.SetToolPhoto(item.toolId, picked)
      notify(`${item.name} の写真を保存しました`)
      picked = ''
      dispatch('changed')
    } catch (e) {
      fail(e)
    }
    saving = false
  }

  async function saveDetails() {
    const details = { ...form, tier: Math.min(Number(form.tier) || 0, tiers) }
    // 置き場所 and the shelf are both names on the map, and the daily check counts
    // by the place: a new shelf is a new place, and taking the tool off its
    // shelf empties a place that was only that shelf.
    let place = tool.location
    if (details.shelf !== d.shelf || !place) {
      place = shelfOf(details.shelf)?.name ?? (place === shelf?.name ? '' : place)
    }
    try {
      await api.SetToolDetails(tool.id, details)
      if (place !== tool.location) await api.SetToolLocation(tool.id, place)
      form = details
      notify(`${item.name} の分類と棚を保存しました`)
      dispatch('changed')
    } catch (e) {
      fail(e)
    }
  }
</script>

<svelte:window on:keydown={(e) => e.key === 'Escape' && !covered && close()} />

<!-- !mt-0: the screen spaces its parts apart, which would push this overlay down. -->
<div class="fixed inset-0 z-20 !mt-0 grid place-items-center bg-black/40 p-4" role="presentation" on:click|self={close}>
  <div class="card max-h-full w-full max-w-2xl overflow-auto" role="dialog" aria-modal="true" aria-label={item.name}>
    <div class="flex items-start justify-between gap-3">
      <div>
        <h3 class="text-xl font-bold">
          {item.name}
          <span class="chip ml-2 align-middle {state.cls}">
            {state.label}{#if stateOf(item) === 'overdue'}　{item.overdueDays}日{/if}
          </span>
        </h3>
        <p class="text-sm tabular-nums text-m3-on-surface-variant">
          {[d.code, d.regNo, `JAN ${item.jan}`].filter(Boolean).join(' ／ ')}{#if !item.hasCode}（コードなし）{/if}
        </p>
      </div>
      <button class="btn btn-outlined" on:click={close}>閉じる</button>
    </div>

    <div class="mt-4 flex flex-wrap gap-4">
      <dl class="grid min-w-0 flex-1 grid-cols-[auto_1fr] content-start gap-x-4 gap-y-1">
        <dt>型番</dt>
        <dd>{d.model || '—'}</dd>
        <dt>カテゴリ</dt>
        <dd>{d.category || '—'}</dd>
        <dt>保管エリア</dt>
        <dd>{areaOfShelf(d.shelf)?.name ?? '—'}</dd>
        <dt>棚・段</dt>
        <dd>{shelf ? `${shelf.id} ${shelf.name}${d.tier ? ` ／ ${d.tier}段目` : ''}` : '未設定'}</dd>
        <dt>置き場所</dt>
        <dd>{item.location || '未設定'}</dd>
        <dt>貸出区分</dt>
        <dd>
          {#if tag}
            <span class="chip gap-1 bg-m3-surface-container">
              <span class="h-2.5 w-2.5 rounded-full" style="background:{tag.color}"></span>{tag.label}
            </span>
          {:else}
            未設定
          {/if}
        </dd>
        <dt>貸出ルール</dt>
        <dd>{[tag?.rule, d.note].filter(Boolean).join(' / ') || '特記事項なし'}</dd>
        <dt>用途説明</dt>
        <dd class="whitespace-pre-line">{d.description || '—'}</dd>
        <dt>別名</dt>
        <dd>{d.aliases || '—'}</dd>
      </dl>

      {#if shelf && d.tier}
        <figure class="w-36 text-center text-sm">
          <figcaption class="mb-1 font-bold">保管位置（{shelf.tiers}段棚）</figcaption>
          <ol class="flex flex-col-reverse gap-0.5 rounded-lg border-2 border-m3-outline p-1">
            {#each Array(shelf.tiers) as _, n}
              <li class="rounded py-1 {n + 1 === d.tier ? 'bg-m3-warning-container font-bold' : 'bg-m3-surface-container'}">
                {n + 1}段目{n + 1 === d.tier ? ' ★' : ''}
              </li>
            {/each}
          </ol>
          <p class="mt-1">下から {d.tier} 段目</p>
        </figure>
      {/if}
    </div>

    <div class="mt-4 flex flex-wrap items-center gap-2 border-t border-m3-outline-variant pt-3">
      {#if item.openLoan}
        <button class="btn btn-outlined" on:click={() => change('return', '返却済みにしますか？')}>手動で返却</button>
      {/if}
      {#if item.status === 'stock'}
        <button class="btn btn-outlined" on:click={() => change('repair', '修理中にしますか？')}>修理中</button>
      {/if}
      {#if item.status === 'stock' || item.status === 'loaned'}
        <button class="btn btn-danger" on:click={() => change('lost', '紛失にしますか？')}>紛失</button>
      {/if}
      {#if (item.status === 'repair' || item.status === 'lost') && !item.openLoan}
        <button class="btn btn-outlined" on:click={() => change('stock', '貸出可能に戻しますか？')}>在庫に戻す</button>
      {/if}
      <button class="btn btn-danger" disabled={item.openLoan} on:click={() => dispatch('remove', [item])}>
        {units.length > 1 ? 'この1個を削除' : '削除'}
      </button>
      {#if units.length > 1}
        <button class="btn btn-danger" disabled={held.length > 0} on:click={() => dispatch('remove', units)}>
          全{units.length}個を削除
        </button>
      {/if}
      {#if shelf}
        <button class="btn btn-tonal ml-auto" on:click={() => dispatch('map')}>地図で表示</button>
      {/if}
      {#if held.length}
        <p class="w-full text-sm text-m3-on-surface-variant">
          返却されていないものは削除できません。先に「手動で返却」してください。
        </p>
      {/if}
    </div>

    <div class="mt-4 border-t border-m3-outline-variant pt-3">
      {#if picked || item.photo}
        <img class="max-h-[40vh] w-full object-contain" src={picked || item.photo} alt="{item.name}の写真" />
      {:else}
        <p class="text-m3-on-surface-variant">写真はまだありません。</p>
      {/if}
      <label class="mt-3 flex flex-col gap-1">
        <span class="font-bold">{item.photo ? '写真を差し替える' : '写真を付ける'}</span>
        <input type="file" accept="image/jpeg,image/png" on:change={choosePhoto} />
        <span class="text-sm text-m3-on-surface-variant">この工具の全部（{tool.total}個）に同じ写真を付けます。</span>
      </label>
      <div class="mt-2 flex justify-end">
        <button class="btn btn-filled" disabled={!picked || saving} on:click={savePhoto}>写真を保存</button>
      </div>
    </div>

    <details class="mt-4 border-t border-m3-outline-variant pt-3">
      <summary class="cursor-pointer font-bold">分類と棚を変更</summary>
      <form class="mt-3 grid grid-cols-2 gap-3" on:submit|preventDefault={saveDetails}>
        <label class="flex flex-col gap-1">管理番号<input class="field" bind:value={form.code} /></label>
        <label class="flex flex-col gap-1">型番<input class="field" bind:value={form.model} /></label>
        <label class="flex flex-col gap-1">
          カテゴリ
          <input class="field" list="tool-categories" bind:value={form.category} />
          <datalist id="tool-categories">
            {#each categories as c}<option value={c}></option>{/each}
          </datalist>
        </label>
        <label class="flex flex-col gap-1">
          貸出区分
          <select class="field" bind:value={form.tag}>
            <option value="">未設定</option>
            {#each TAGS as t}<option value={t.id}>{t.label}</option>{/each}
          </select>
        </label>
        <label class="flex flex-col gap-1">
          棚
          <select class="field" bind:value={form.shelf}>
            <option value="">未設定</option>
            {#each SHELVES as s}<option value={s.id}>{s.id} {s.name}</option>{/each}
          </select>
        </label>
        <label class="flex flex-col gap-1">
          段（下から）
          <select class="field" bind:value={form.tier} disabled={!tiers}>
            <option value={0}>未設定</option>
            {#each Array(tiers) as _, n}<option value={n + 1}>{n + 1}段目</option>{/each}
          </select>
        </label>
        <label class="col-span-2 flex flex-col gap-1">
          用途説明<textarea class="field py-2" rows="2" bind:value={form.description}></textarea>
        </label>
        <label class="col-span-2 flex flex-col gap-1">別名（検索用）<input class="field" bind:value={form.aliases} /></label>
        <label class="col-span-2 flex flex-col gap-1">この工具の貸出の注意<input class="field" bind:value={form.note} /></label>
        <div class="col-span-2 flex justify-end">
          <button class="btn btn-filled">分類と棚を保存</button>
        </div>
      </form>
    </details>
  </div>
</div>

<style>
  dt {
    font-size: 0.875rem;
    color: #44474f;
    white-space: nowrap;
  }
</style>
