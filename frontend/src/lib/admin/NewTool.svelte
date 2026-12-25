<script>
  import { onMount } from 'svelte'
  import * as api from '../api'
  import { errorText, fail, notify } from '../notice'
  import { toPNG } from '../photo'
  import { printPages } from '../print'
  import PlaceSelect, { savePlace } from './PlaceSelect.svelte'

  let tools = []
  let hasCode = true
  let name = ''
  let count = 1
  let chosenPlace = null // 置き場所 picked here; null shows the tool's own
  let photo = ''
  let fileInput
  let added = null // { name, codes, hasCode }
  let busy = false

  $: existing = tools.find((t) => t.name === name.trim())
  $: place = chosenPlace ?? existing?.location ?? ''
  // A tool without a code needs a picture, because it is borrowed by picking it.
  $: ready = name.trim() && count >= 1 && (hasCode || photo || (existing && !existing.hasCode))
  $: photoNote = existing ? '（選ぶと、この工具の写真をすべて差し替えます）' : hasCode ? '（任意）' : '（必須）'

  onMount(load)

  async function load() {
    try {
      tools = await api.Tools()
    } catch (e) {
      fail(e)
    }
  }

  async function choosePhoto() {
    photo = await toPNG(fileInput.files[0])
  }

  async function add() {
    busy = true
    added = null // or a failed try would still say the last one was added
    try {
      const add = hasCode ? api.AddTool : api.AddCodelessTool
      const codes = await add(name, count, photo)
      added = { name: name.trim(), codes, hasCode }
      if (chosenPlace !== null) await keepPlace(added.name, chosenPlace)
      name = ''
      count = 1
      chosenPlace = null
      photo = ''
      if (fileInput) fileInput.value = ''
      await load()
    } catch (e) {
      fail(e)
    }
    busy = false
  }

  // The tool is registered by now, so a failure here has to say so.
  async function keepPlace(toolName, chosen) {
    try {
      await savePlace((await api.Tools()).find((t) => t.name === toolName), chosen)
    } catch (e) {
      notify(`工具は登録しましたが、置き場所を保存できませんでした: ${errorText(e)}`, 'error')
    }
  }

  async function printOut() {
    try {
      printPages(await api.LabelPages(added.codes))
    } catch (e) {
      fail(e)
    }
  }

  async function save() {
    try {
      const path = await api.SaveLabels(added.codes)
      if (path) notify(`保存しました：${path}`)
    } catch (e) {
      fail(e)
    }
  }
</script>

<form class="card space-y-4" on:submit|preventDefault={add}>
  <fieldset class="flex flex-wrap gap-6">
    <legend class="mb-1 font-bold">種類</legend>
    <label class="flex min-h-[44px] items-center gap-2">
      <input type="radio" bind:group={hasCode} value={true} /> ラベル（JANコード）を貼る
    </label>
    <label class="flex min-h-[44px] items-center gap-2">
      <input type="radio" bind:group={hasCode} value={false} /> コードを貼れない
    </label>
  </fieldset>

  <div class="flex flex-wrap gap-4">
    <label class="flex flex-col gap-1">
      <span class="font-bold">工具名</span>
      <input class="field w-72" bind:value={name} list="tool-names" autocomplete="off" />
      <datalist id="tool-names">
        {#each tools as tool}<option value={tool.name}></option>{/each}
      </datalist>
    </label>
    <label class="flex flex-col gap-1">
      <span class="font-bold">個数</span>
      <input class="field w-28" type="number" min="1" max="200" bind:value={count} />
    </label>
    <label class="flex flex-col gap-1">
      <span class="font-bold">置き場所</span>
      <PlaceSelect value={place} current={existing?.location} on:change={(e) => (chosenPlace = e.target.value)} />
    </label>
  </div>
  {#if existing}
    <p class="text-m3-on-surface-variant">
      「{existing.name}」は登録済みです（{existing.total}個）。個体番号の続きから追加します。置き場所を変えると、この工具の全部に反映します。
    </p>
  {/if}

  <label class="flex flex-col gap-1">
    <span class="font-bold">写真{photoNote}</span>
    <input bind:this={fileInput} type="file" accept="image/jpeg,image/png" on:change={choosePhoto} />
    <span class="text-sm text-m3-on-surface-variant">工具コードの名前（例：2000000100012.png）で保存します。</span>
  </label>
  {#if photo}
    <img class="max-h-48 rounded-lg" src={photo} alt="選んだ写真" />
  {/if}

  <button class="btn btn-filled" disabled={!ready || busy}>追加</button>
</form>

{#if added}
  <section class="card space-y-3" role="status">
    <p class="text-lg font-bold">「{added.name}」を {added.codes.length}個 登録しました</p>
    <p class="break-all tabular-nums text-m3-on-surface-variant">{added.codes.join('　')}</p>
    {#if added.hasCode}
      <div class="flex gap-3">
        <button class="btn btn-filled" on:click={printOut}>印刷（A4シール用紙）</button>
        <button class="btn btn-tonal" on:click={save}>PDFで保存（A4シール用紙）</button>
      </div>
      <p class="rounded-xl bg-m3-warning-container px-4 py-3 text-m3-on-warning-container">
        シールに印刷して、工具に貼ってください。印刷は 100%（拡大縮小なし）にします。
      </p>
    {:else}
      <p>ラベルは出力しません。貸出画面の「コードがない工具」に表示されます。</p>
    {/if}
  </section>
{/if}
