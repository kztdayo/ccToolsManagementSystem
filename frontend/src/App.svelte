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
  import LoanList from './lib/admin/LoanList.svelte'
  import Holidays from './lib/admin/Holidays.svelte'

  // The staff screens of the first screen.
  const staff = [
    { id: 'tools', label: '工具リスト', component: ToolList, wide: true },
    { id: 'new', label: '新規工具追加', component: NewTool },
    { id: 'check', label: '朝夕の確認', component: CheckBoard },
    { id: 'loans', label: '貸出リスト', component: LoanList },
    { id: 'holidays', label: '祝日・休館日', component: Holidays },
  ]
  const tabs = [{ id: 'kiosk', label: '貸出・返却' }, ...staff]
  // These open with the password: the loan list, and the admin screen (settings
  // and CSV export).
  const guarded = ['loans', 'admin']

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

  // Leaving the guarded screens locks them again. The admin screen asks for the
  // password even from the loan list, so that its warning is always shown.
  async function select(id) {
    if (!guarded.includes(id)) {
      await api.CloseAdmin()
      view = id
    } else if (view === id || (id !== 'admin' && guarded.includes(view))) {
      view = id
    } else {
      wanted = id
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
          <div class="mx-auto space-y-5 {current.wide ? 'max-w-[1600px]' : 'max-w-5xl'}">
            <h2 class="text-2xl font-bold">{current.label}</h2>
            <svelte:component this={current.component} />
          </div>
        </main>
      {/if}
    </div>
  </div>
  {#if wanted}
    <PinDialog title="職員用のパスワードを入力してください" submit={openStaff} cancellable on:cancel={() => (wanted = null)}>
      {#if wanted === 'admin'}
        <div class="mb-3 rounded-xl border-2 border-m3-error p-3 text-left text-m3-error">
          <p class="text-center text-xl font-bold">管理メニュー</p>
          <!-- Each half stays whole, so a line never breaks inside a word. -->
          <p class="mt-2 text-lg font-bold">
            <span class="inline-block">【重要】システムの管理者及びリーダーに</span><span class="inline-block">了承を得て操作を行ってください。</span>
          </p>
          <p class="mt-3 font-bold">このメニューでできること</p>
          <ul class="list-disc pl-6 text-sm">
            <li>すべての貸出記録をCSVで保存する</li>
            <li>工具コードの一覧をCSVやテプラ用のExcelで保存する</li>
            <li>利用者DB（ccgateman）の場所を指定する</li>
            <li>督促メールの件名と本文を変える</li>
            <li>Webページを今すぐ反映する、ブラウザで開く</li>
            <li>毎日のバックアップ先を指定する</li>
            <li>ラベル用紙（A4）の寸法を変える</li>
            <li>パスワードを変える</li>
          </ul>
        </div>
      {/if}
    </PinDialog>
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
