<script>
  import { createEventDispatcher, onMount } from 'svelte'
  import { normalize } from './util'

  export let label
  export let paused = false // true while a dialog is open

  const dispatch = createEventDispatcher()
  let input
  let value = ''

  onMount(() => input.focus())
  export const focus = (options) => input?.focus(options)

  function submit() {
    const text = value.trim()
    value = ''
    dispatch(text ? 'scan' : 'empty', text)
  }

  function onKeydown(e) {
    if (e.key !== 'Enter' || e.isComposing) return
    e.preventDefault()
    submit()
  }

  // With the Japanese IME on, the reader's Enter only confirms the text.
  function onCompositionEnd() {
    if (/^20\d{11}$/.test(normalize(input.value))) {
      value = input.value
      submit()
    }
  }

  // A reader types like a keyboard: catch its keystrokes even after a button
  // was clicked, so they are not lost and its Enter does not press that button.
  function onWindowKeydown(e) {
    if (paused || e.ctrlKey || e.altKey || e.metaKey || e.key.length !== 1 || e.key === ' ') return
    if (!e.target.matches('input, textarea, select')) input.focus()
  }
</script>

<svelte:window on:keydown={onWindowKeydown} />

<input
  bind:this={input}
  bind:value
  on:keydown={onKeydown}
  on:compositionend={onCompositionEnd}
  class="field w-full max-w-md text-center text-2xl"
  autocomplete="off"
  spellcheck="false"
  aria-label={label}
/>
