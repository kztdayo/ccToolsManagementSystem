<script>
  import { createEventDispatcher } from 'svelte'

  export let current // id of the screen shown
  export let tabs // [{ id, label }]

  const dispatch = createEventDispatcher()

  $: look = (id) =>
    current === id ? 'bg-m3-secondary-container text-m3-on-secondary-container' : 'hover:bg-m3-surface-container-high'
</script>

<!-- Tighter below 1024px, so that it stays one row in the smallest window (900px). -->
<header class="flex flex-wrap items-center gap-x-3 gap-y-2 bg-m3-surface-container px-4 py-3 lg:gap-x-4 lg:px-6">
  <h1 class="text-xl font-bold">物品管理システム</h1>
  <nav class="flex flex-1 flex-wrap items-center gap-1" aria-label="画面の切り替え">
    {#each tabs as tab (tab.id)}
      <button
        class="btn px-2.5 lg:px-4 {look(tab.id)}"
        aria-current={current === tab.id ? 'page' : undefined}
        on:click={() => dispatch('select', tab.id)}
      >
        {tab.label}
      </button>
    {/each}
    <button
      class="btn btn-outlined ml-auto {current === 'admin' ? 'bg-m3-secondary-container' : ''}"
      aria-current={current === 'admin' ? 'page' : undefined}
      on:click={() => dispatch('select', 'admin')}
    >
      管理
    </button>
  </nav>
</header>
