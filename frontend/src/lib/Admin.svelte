<script>
  import { createEventDispatcher } from 'svelte'
  import Export from './admin/Export.svelte'
  import Settings from './admin/Settings.svelte'

  export let state

  const dispatch = createEventDispatcher()
  const tabs = [
    { id: 'export', label: 'CSV出力', component: Export },
    { id: 'settings', label: '設定', component: Settings },
  ]
  let current = tabs[0]
</script>

<div class="flex h-full">
  <nav class="flex w-48 shrink-0 flex-col gap-1 bg-m3-surface-container p-3" aria-label="管理メニュー">
    <h1 class="px-3 py-2 text-lg font-bold">管理</h1>
    {#each tabs as tab}
      <button
        class="btn justify-start {current === tab
          ? 'bg-m3-secondary-container text-m3-on-secondary-container'
          : 'hover:bg-m3-surface-container-high'}"
        aria-current={current === tab ? 'page' : undefined}
        on:click={() => (current = tab)}
      >
        {tab.label}
      </button>
    {/each}
    <button class="btn btn-outlined mt-auto" on:click={() => dispatch('close')}>管理を閉じる</button>
  </nav>

  <main class="flex-1 overflow-auto p-6">
    <div class="mx-auto max-w-5xl space-y-5">
      <h2 class="text-2xl font-bold">{current.label}</h2>
      <svelte:component this={current.component} {state} />
    </div>
  </main>
</div>
