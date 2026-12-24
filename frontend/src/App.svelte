<script>
  import { onMount } from 'svelte'
  import * as api from './lib/api'
  import { notice, confirmRequest, fail } from './lib/notice'
  import PinDialog from './lib/PinDialog.svelte'
  import Kiosk from './lib/Kiosk.svelte'
  import Admin from './lib/Admin.svelte'
  import TopBar from './lib/TopBar.svelte'
  import CheckBoard from './lib/admin/CheckBoard.svelte'
  import ToolList from './lib/admin/ToolList.svelte'
  import NewTool from './lib/admin/NewTool.svelte'
  import Users from './lib/admin/Users.svelte'
  import Holidays from './lib/admin/Holidays.svelte'

  // The staff screens of the first screen. They show names, so they open with
  // the password; so does the admin screen (settings and CSV export).
  const staff = [
    { id: 'check', label: '朝夕の確認', component: CheckBoard },
    { id: 'tools', label: '工具リスト', component: ToolList },
    { id: 'new', label: '新規工具追加', component: NewTool },
    { id: 'users', label: '利用者', component: Users },
    { id: 'holidays', label: '祝日・休館日', component: Holidays },
  ]
  const tabs = [{ id: 'kiosk', label: '貸出・返却' }, ...staff]

  let state = null
  let view = 'kiosk'
  let wanted = null // screen waiting for the password

  $: current = staff.find((s) => s.id === view)

  onMount(async () => {
    try {
      await api.CloseAdmin() // a reload must not leave the admin screens open
      state = await api.State()
    } catch (e) {
      fail(e)
    }
  })

  async function unlock(run, pin) {
    await run(pin)
    state = await api.State()
  }

  // Going back to lending locks the staff screens again.
  async function select(id) {
    if (id === 'kiosk') {
      await api.CloseAdmin()
      view = 'kiosk'
    } else if (view === 'kiosk') {
      wanted = id
    } else {
      view = id
    }
  }

  async function openStaff(pin) {
    await api.OpenAdmin(pin)
    view = wanted
    wanted = null
  }

  function answer(yes) {
    $confirmRequest.resolve(yes)
    confirmRequest.set(null)
  }
</script>

{#if !state}
  <p class="p-8">読み込み中…</p>
{:else if state.error}
  <div class="card m-8 border-m3-error text-m3-error">{state.error}</div>
{:else if !state.hasPin}
  <PinDialog
    title="最初に、数字4桁のパスワードを決めてください"
    confirm
    submit={(pin) => unlock(api.SetupPIN, pin)}
  />
{:else if !state.unlocked}
  <PinDialog title="パスワードを入力してください" submit={(pin) => unlock(api.Unlock, pin)} />
{:else}
  <div class="flex h-full flex-col">
    <TopBar current={view} {tabs} on:select={(e) => select(e.detail).catch(fail)} />
    <div class="min-h-0 flex-1">
      {#if view === 'kiosk'}
        <Kiosk paused={!!wanted} />
      {:else if view === 'admin'}
        <Admin {state} on:close={() => select('kiosk').catch(fail)} />
      {:else}
        <main class="h-full overflow-auto p-6">
          <div class="mx-auto max-w-5xl space-y-5">
            <h2 class="text-2xl font-bold">{current.label}</h2>
            <svelte:component this={current.component} />
          </div>
        </main>
      {/if}
    </div>
  </div>
  {#if wanted}
    <PinDialog title="職員用のパスワードを入力してください" submit={openStaff} cancellable on:cancel={() => (wanted = null)} />
  {/if}
{/if}

{#if $confirmRequest}
  <div class="fixed inset-0 z-40 grid place-items-center bg-black/40 p-4">
    <div class="card w-full max-w-md" role="alertdialog" aria-modal="true">
      <p class="mb-5 whitespace-pre-line text-lg">{$confirmRequest.message}</p>
      <div class="flex justify-end gap-3">
        <button class="btn btn-outlined" on:click={() => answer(false)}>やめる</button>
        <button class="btn btn-filled" on:click={() => answer(true)}>はい</button>
      </div>
    </div>
  </div>
{/if}

{#if $notice}
  <div
    class="fixed bottom-6 left-1/2 z-50 -translate-x-1/2 rounded-xl px-5 py-3 font-bold shadow-lg {$notice.kind ===
    'error'
      ? 'bg-m3-error text-m3-on-error'
      : 'bg-m3-on-surface text-m3-surface'}"
    role="status"
  >
    {$notice.text}
  </div>
{/if}
