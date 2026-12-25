<script>
  import * as api from '../api'
  import { fail, notify } from '../notice'
  import TepraSteps from './TepraSteps.svelte'

  async function save(write) {
    try {
      const path = await write()
      if (path) notify(`保存しました：${path}`)
    } catch (e) {
      fail(e)
    }
  }
</script>

<div class="card space-y-3">
  <p>すべての貸出記録を、名前・工具名・工具コード・貸出日付・返却日付の形で保存します。未返却の返却日付は空欄です。</p>
  <p class="rounded-xl bg-m3-warning-container px-4 py-3 text-m3-on-warning-container">
    名前が入るので、保存したファイルは職員が管理してください。
  </p>
  <button class="btn btn-filled" on:click={() => save(api.ExportCSV)}>CSVを保存</button>
</div>

<div class="card space-y-3">
  <p>コードを貼る工具の一覧を、工具1個につき1行で保存します。CSVはA列が工具コード、B列が工具名です。「コードを貼れない」で登録した工具は入りません。</p>
  <div class="flex flex-wrap gap-3">
    <button class="btn btn-filled" on:click={() => save(api.ExportCodeExcel)}>テプラ用のExcelを保存</button>
    <button class="btn btn-tonal" on:click={() => save(api.ExportCodeCSV)}>工具コードのCSVを保存</button>
  </div>
  <TepraSteps />
</div>
