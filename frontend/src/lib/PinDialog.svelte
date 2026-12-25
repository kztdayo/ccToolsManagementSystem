<script>
  import { createEventDispatcher, onMount, tick } from 'svelte'
  import { normalize } from './util'
  import { errorText } from './notice'

  export let title
  export let message = '' // what the password is asked for, shown above the box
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

<!-- !mt-0: a screen that spaces its parts apart would push this overlay down. -->
<div class="fixed inset-0 z-30 !mt-0 grid place-items-center bg-black/40 p-4">
  <div class="card max-h-full w-full max-w-lg overflow-auto text-center" role="dialog" aria-modal="true">
    <slot />
    <h2 class="mb-4 text-lg font-bold">{confirm && first ? 'もう一度入力してください' : title}</h2>
    {#if message}
      <p class="mb-4 max-h-48 overflow-y-auto whitespace-pre-line text-left">{message}</p>
    {/if}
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
