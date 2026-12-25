<script context="module">
  // Labels are printed with TEPRA: the app saves the data, its software prints.
  import * as api from '../api'
  import { fail, notify } from '../notice'

  /** Saves the label data of the units chosen or just added. */
  export async function saveTepra(codes) {
    try {
      const path = await api.ExportCodeExcelOf(codes)
      if (path) notify(`保存しました：${path}`)
    } catch (e) {
      fail(e)
    }
  }
</script>

<div class="text-sm text-m3-on-surface-variant">
  <p>テプラ用のExcel（A列から：工具名、置き場所、工具コード、バーコードの12桁）の使い方（TEPRA Label Editor SPC10）：</p>
  <ol class="list-decimal pl-6">
    <li>「備品管理」を選び、「複数データ（流し込み）」でこのファイルを指定する</li>
    <li>「1行目を列タイトルとして使用する」にチェックを入れる</li>
    <li>「バーコード」は「JAN-13」を選ぶ（13桁目はテプラが付けます）</li>
  </ol>
</div>
