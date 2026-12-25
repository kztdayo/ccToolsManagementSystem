<script>
  // The mails to the people past the deadline: who gets one, what it says, and
  // how sending went.
  import { createEventDispatcher, onMount } from 'svelte'
  import * as api from '../api'
  import { errorText } from '../notice'

  export let only = [] // the people ticked in the loan list; none means everyone

  const dispatch = createEventDispatcher()

  let list = null
  let chosen = []
  let results = null
  let sending = false
  let error = ''

  const canSend = (target) => !target.problem && !target.sentToday

  onMount(async () => {
    try {
      const all = await api.Reminders()
      if (only.length) all.targets = all.targets.filter((t) => only.includes(t.userId))
      list = all
      chosen = list.targets.filter(canSend).map((t) => t.userId)
    } catch (e) {
      error = errorText(e)
    }
  })

  async function send() {
    sending = true
    error = ''
    try {
      results = await api.SendReminders(chosen)
      dispatch('sent')
    } catch (e) {
      error = errorText(e)
    }
    sending = false
  }

  // Not while sending, or how it went would be lost.
  const close = () => !sending && dispatch('close')
</script>

<svelte:window on:keydown={(e) => e.key === 'Escape' && close()} />

<!-- !mt-0: the screen spaces its parts apart, which would push this overlay down. -->
<div class="fixed inset-0 z-20 !mt-0 grid place-items-center bg-black/40 p-4" role="presentation" on:click|self={close}>
  <div class="card max-h-full w-full max-w-2xl overflow-auto" role="dialog" aria-modal="true" aria-label="督促メール">
    <div class="flex items-start justify-between gap-3">
      <h3 class="text-xl font-bold">督促メール</h3>
      <button class="btn btn-outlined" disabled={sending} on:click={close}>閉じる</button>
    </div>

    {#if results}
      <ul class="mt-3 space-y-2">
        {#each results as r}
          <li class="rounded-xl border border-m3-outline-variant p-3">
            <span class="font-bold">{r.name}</span>
            <span class="block break-all text-sm">{r.address}</span>
            {#if r.error}
              <span class="block break-all text-m3-error">{r.error}</span>
            {:else}
              <span class="chip bg-m3-success-container text-m3-on-success-container">Outlookに渡しました</span>
            {/if}
          </li>
        {/each}
      </ul>
    {:else if list}
      {#if list.notice}
        <p class="mt-3 rounded-xl bg-m3-warning-container px-4 py-3 text-m3-on-warning-container">{list.notice}</p>
      {:else}
        <p class="mt-3">このPCの従来版Outlookから送ります。文面は「管理」→「設定」で変えられます。</p>
      {/if}

      <ul class="mt-3 space-y-2">
        {#each list.targets as target (target.userId)}
          <li class="rounded-xl border border-m3-outline-variant p-3">
            <label class="flex items-start gap-3">
              <input class="mt-1" type="checkbox" bind:group={chosen} value={target.userId} disabled={!canSend(target)} />
              <span class="min-w-0 flex-1">
                <span class="font-bold">{target.name}</span>
                {#if target.sentToday}
                  <span class="chip ml-2 bg-m3-surface-container-high">今日は送信済み</span>
                {/if}
                {#if target.problem}
                  <span class="block text-sm text-m3-error">送れません: {target.problem}</span>
                {:else}
                  <span class="block break-all text-sm text-m3-on-surface-variant">{target.address}</span>
                {/if}
              </span>
            </label>
            {#if !target.problem}
              <details class="ml-7 mt-1">
                <summary class="cursor-pointer text-sm font-bold text-m3-primary">件名と本文を確認</summary>
                <div class="mt-1 rounded-lg bg-m3-surface-container p-3 text-sm">
                  <p class="font-bold">件名: {target.subject}</p>
                  <p class="mt-2 whitespace-pre-wrap">{target.body}</p>
                </div>
              </details>
            {/if}
          </li>
        {:else}
          <li class="py-4 text-center text-m3-on-surface-variant">期限を過ぎている人はいません</li>
        {/each}
      </ul>

      <div class="mt-4 flex justify-end">
        <button class="btn btn-filled" disabled={!!list.notice || !chosen.length || sending} on:click={send}>
          {sending ? '送信中…' : `${chosen.length}人に送信`}
        </button>
      </div>
    {:else if !error}
      <p class="mt-3">読み込んでいます…</p>
    {/if}

    {#if error}
      <p class="mt-3 break-all rounded-lg bg-m3-error-container px-4 py-3 font-bold text-m3-on-error-container" role="alert">
        {error}
      </p>
    {/if}
  </div>
</div>
