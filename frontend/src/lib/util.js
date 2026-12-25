const pad = (n) => String(n).padStart(2, '0')
const week = '日月火水木金土'

/** Full-width input (Japanese IME on) becomes half-width. */
export const normalize = (s) =>
  s
    .replace(/[！-～]/g, (c) => String.fromCharCode(c.charCodeAt(0) - 0xfee0))
    .replace(/　/g, ' ')
    .trim()

export function dateOnly(value) {
  if (!value) return ''
  const d = new Date(value.length === 10 ? `${value}T00:00:00` : value)
  return `${d.getMonth() + 1}/${d.getDate()}(${week[d.getDay()]})`
}

export function dateTime(value) {
  if (!value) return ''
  const d = new Date(value)
  return `${dateOnly(value)} ${pad(d.getHours())}:${pad(d.getMinutes())}`
}

/** Calendar days since the day of value: 0 on that day. */
export function daysSince(value, now = new Date()) {
  const day = (d) => Date.UTC(d.getFullYear(), d.getMonth(), d.getDate()) / 86400000
  return day(now) - day(new Date(value))
}

export const STATES = {
  stock: { label: '貸出可能', cls: 'bg-m3-success-container text-m3-on-success-container' },
  inside: { label: '貸出不可', cls: 'bg-m3-warning-container text-m3-on-warning-container' },
  loaned: { label: '貸出中', cls: 'bg-m3-primary-container text-m3-on-primary-container' },
  overdue: { label: '期限超過', cls: 'bg-m3-error text-m3-on-error' },
  repair: { label: '修理中', cls: 'bg-m3-warning-container text-m3-on-warning-container' },
  lost: { label: '紛失', cls: 'bg-m3-surface-container-high text-m3-on-surface' },
}

// A unit on the shelf whose tool is not for loan is shown as that.
export const stateOf = (item) => {
  if (item.status === 'loaned' && item.overdueDays > 0) return 'overdue'
  return item.status === 'stock' && item.tag === 'red' ? 'inside' : item.status
}
