<script>
  import { createEventDispatcher, onMount, tick } from 'svelte'
  import { normalize } from './util'
  import { errorText } from './notice'

  export let title
  export let submit // async (pin) => void, throws when rejected
  export let confirm = false // ask twice when setting a new password
  export let cancellable = false

  const dispatch = createEventDispatcher()
  let input
  let value = ''
  let first = ''
  let error = ''
  let busy = false

  onMount(() => input.focus())

  async function onInput() {
    value = normalize(value).replace(/\D/g, '').slice(0, 4)
    if (value.length < 4 || busy) return
    const pin = value
    value = ''
    error = ''
    if (confirm && !first) {
      first = pin
      return
    }
    if (confirm && pin !== first) {
      first = ''
      error = '2回の入力が違います。最初からやり直してください'
      return
    }
    busy = true
    try {
      await submit(pin)
    } catch (e) {
      error = errorText(e)
      first = ''
    }
    busy = false
    await tick()
    input?.focus()
  }
</script>

<svelte:window on:keydown={(e) => cancellable && e.key === 'Escape' && dispatch('cancel')} />

<div class="fixed inset-0 z-30 grid place-items-center bg-black/40 p-4">
  <div class="card w-full max-w-lg text-center" role="dialog" aria-modal="true">
    <h2 class="mb-4 text-lg font-bold">{confirm && first ? 'もう一度入力してください' : title}</h2>
    <input
      bind:this={input}
      bind:value
      on:input={onInput}
      class="field w-44 text-center text-3xl tracking-[0.5em]"
      type="password"
      inputmode="numeric"
      autocomplete="off"
      aria-label="4桁のパスワード"
      disabled={busy}
    />
    <p class="mt-3 min-h-[1.5rem] text-m3-error" role="alert">{error}</p>
    {#if cancellable}
      <button class="btn btn-outlined mt-2" on:click={() => dispatch('cancel')}>やめる</button>
    {/if}
  </div>
</div>
