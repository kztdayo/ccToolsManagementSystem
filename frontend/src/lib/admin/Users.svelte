<script>
  import { onMount } from 'svelte'
  import * as api from '../api'
  import { errorText } from '../notice'

  let users = []
  let error = ''
  let loaded = false

  onMount(load)

  // The list belongs to ccgateman; this screen only shows it.
  async function load() {
    try {
      users = await api.Users()
      error = ''
    } catch (e) {
      users = []
      error = errorText(e)
    }
    loaded = true
  }
</script>

<section class="card space-y-3">
  <h3 class="text-lg font-bold">利用者（ccgateman の登録）</h3>
  <p class="text-m3-on-surface-variant">登録や変更は ccgateman で行ってください。ここでは確認だけできます。</p>
  {#if error}
    <p class="break-all rounded-lg bg-m3-error-container px-4 py-3 font-bold text-m3-on-error-container">{error}</p>
  {/if}
  <button class="btn btn-outlined" on:click={load}>読み直す</button>
</section>

<div class="card overflow-x-auto p-0">
  <table class="table">
    <thead><tr><th>名前</th><th>学生番号</th></tr></thead>
    <tbody>
      {#each users as u}
        <tr>
          <td class="font-bold">{u.name}</td>
          <td>{u.studentNo || '—'}</td>
        </tr>
      {:else}
        <tr><td colspan="2">{loaded && !error ? 'ccgateman に利用者が登録されていません' : '—'}</td></tr>
      {/each}
    </tbody>
  </table>
</div>
