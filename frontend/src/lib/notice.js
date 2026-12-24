import { writable } from 'svelte/store'

export const notice = writable(null)
export const confirmRequest = writable(null)

let timer
export function notify(text, kind = 'info') {
  notice.set({ text, kind })
  clearTimeout(timer)
  timer = setTimeout(() => notice.set(null), 6000)
}

export const errorText = (e) => (typeof e === 'string' ? e : e?.message || '失敗しました')
export const fail = (e) => notify(errorText(e), 'error')

/** Shows a yes/no dialog and resolves to the answer. */
export const ask = (message) =>
  new Promise((resolve) => confirmRequest.set({ message, resolve }))
