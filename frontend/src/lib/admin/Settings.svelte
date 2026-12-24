<script>
  import { onMount } from 'svelte'
  import * as api from '../api'
  import { fail, notify } from '../notice'
  import { normalize } from '../util'

  export let state

  let settings = null
  let pin = ''
  let pinAgain = ''

  const SHEET_FIELDS = [
    ['cols', '列数'],
    ['rows', '行数'],
    ['labelWidth', 'ラベルの幅 mm'],
    ['labelHeight', 'ラベルの高さ mm'],
    ['marginTop', '上の余白 mm'],
    ['marginLeft', '左の余白 mm'],
  ]

  onMount(load)

  async function load() {
    try {
      settings = await api.Settings()
    } catch (e) {
      fail(e)
    }
  }

  // Runs an action and says so when it worked.
  async function attempt(action, done) {
    try {
      await action()
      notify(done)
    } catch (e) {
      fail(e)
    }
  }

  async function changePIN() {
    const a = normalize(pin)
    if (a !== normalize(pinAgain)) return notify('2回の入力が違います', 'error')
    await attempt(async () => {
      await api.ChangePIN(a)
      pin = pinAgain = ''
    }, 'パスワードを変更しました')
  }

  async function chooseBackupDir() {
    try {
      const dir = await api.ChooseBackupDir()
      if (dir) settings.backupDir = dir
    } catch (e) {
      fail(e)
    }
  }

  async function chooseUserDB() {
    try {
      const file = await api.ChooseUserDB()
      if (file) settings.userDb = file
    } catch (e) {
      fail(e)
    }
  }

  // Refreshes only its own fields, so unsaved edits in the other forms stay.
  async function saveUserDB() {
    try {
      const count = await api.SaveUserDB(settings.userDb)
      notify(`保存しました。利用者 ${count}人を参照できます`)
    } catch (e) {
      fail(e)
      return
    }
    try {
      const { userDb, userDbInUse } = await api.Settings()
      settings = { ...settings, userDb, userDbInUse }
    } catch (e) {
      fail(e)
    }
  }

  async function publish() {
    try {
      const changed = await api.PublishNow()
      notify(changed ? 'Webページに反映しました' : '前回から変更はありません')
    } catch (e) {
      fail(e)
    }
  }
</script>

{#if settings}
  <form class="card space-y-3" on:submit|preventDefault={saveUserDB}>
    <h3 class="text-lg font-bold">利用者DB（ccgateman）</h3>
    <p class="text-m3-on-surface-variant">
      ccgateman の osuccgate.db を読み取るだけで、変更しません。空欄の場合は、起動時の指定を使います。
    </p>
    <p class="break-all">使用中: {settings.userDbInUse || '指定されていません'}</p>
    <div class="flex flex-wrap gap-3">
      <input class="field min-w-[20rem] flex-1" bind:value={settings.userDb} placeholder="例: C:\ccgate\osuccgate.db" aria-label="利用者DBの場所" />
      <button type="button" class="btn btn-outlined" on:click={chooseUserDB}>ファイルを選ぶ</button>
      <button class="btn btn-filled">保存</button>
    </div>
  </form>

  <section class="card space-y-3">
    <h3 class="text-lg font-bold">Webページ（このPCだけで表示）</h3>
    <p>
      {state.webUrl || '開始できていません'}
      <span class="text-m3-on-surface-variant">　起動時と毎時00分・30分に、変更があれば更新します。</span>
    </p>
    <div class="flex gap-3">
      <button class="btn btn-tonal" on:click={publish}>今すぐ反映</button>
      <button class="btn btn-outlined" on:click={() => api.OpenWebPage().catch(fail)}>ブラウザで開く</button>
    </div>
  </section>

  <form
    class="card space-y-3"
    on:submit|preventDefault={() => attempt(() => api.SaveBackupDir(settings.backupDir), '保存して、バックアップしました')}
  >
    <h3 class="text-lg font-bold">毎日のバックアップ先</h3>
    <p class="text-m3-on-surface-variant">
      別のドライブのフォルダを指定してください。空欄の場合は {settings.defaultBackupDir}
    </p>
    <p class="text-m3-on-surface-variant">
      データベースは日付ごとに残します。写真は「photos」フォルダに、増えた分と変わった分をコピーします。
    </p>
    <div class="flex flex-wrap gap-3">
      <input class="field min-w-[20rem] flex-1" bind:value={settings.backupDir} placeholder="例: E:\cctools-backup" aria-label="バックアップ先" />
      <button type="button" class="btn btn-outlined" on:click={chooseBackupDir}>フォルダを選ぶ</button>
      <button class="btn btn-filled">保存</button>
    </div>
  </form>

  <form
    class="card space-y-3"
    on:submit|preventDefault={() => attempt(() => api.SaveSheet(settings.sheet), 'ラベル用紙の設定を保存しました')}
  >
    <h3 class="text-lg font-bold">ラベル用紙（A4）</h3>
    <div class="flex flex-wrap gap-4">
      {#each SHEET_FIELDS as [key, label]}
        <label class="flex flex-col gap-1">
          <span class="text-sm font-bold">{label}</span>
          <input class="field w-32" type="number" step="0.1" min="0" bind:value={settings.sheet[key]} />
        </label>
      {/each}
    </div>
    <button class="btn btn-filled">保存</button>
  </form>

  <form class="card space-y-3" on:submit|preventDefault={changePIN}>
    <h3 class="text-lg font-bold">パスワードの変更（数字4桁）</h3>
    <div class="flex flex-wrap gap-3">
      <input class="field w-40" type="password" inputmode="numeric" maxlength="4" bind:value={pin} placeholder="新しい番号" aria-label="新しいパスワード" autocomplete="off" />
      <input class="field w-40" type="password" inputmode="numeric" maxlength="4" bind:value={pinAgain} placeholder="もう一度" aria-label="新しいパスワード（確認）" autocomplete="off" />
      <button class="btn btn-filled" disabled={pin.length !== 4 || pinAgain.length !== 4}>変更</button>
    </div>
  </form>
{/if}
