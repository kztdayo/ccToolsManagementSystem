<script>
  import * as api from '../api'
  import { fail, notify } from '../notice'

  async function save() {
    try {
      const path = await api.ExportCSV()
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
  <button class="btn btn-filled" on:click={save}>CSVを保存</button>
</div>
