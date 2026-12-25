// Searching and filtering of the tool list, with the rules of docs/kougu7.html.
import { AREAS, FLOOR, OBJECTS, SHELVES } from './floor1.js'
import { stateOf } from './util.js'

export const OBJECT_TYPES = { desk: '机・作業台', machine: '大型機器', door: '出入口' }

export const shelfOf = (id) => SHELVES.find((s) => s.id === id)
export const areaOfShelf = (id) => AREAS.find((a) => a.id === shelfOf(id)?.areaId)

/** The area that holds the middle of a thing on the map. */
export function areaAt({ x, y, width, height }) {
  const [cx, cy] = [x + width / 2, y + height / 2]
  return AREAS.find((a) => cx >= a.x && cx <= a.x + a.width && cy >= a.y && cy <= a.y + a.height)
}

/** Width and case folded, katakana as hiragana, every dash alike. */
export const forSearch = (text) =>
  String(text ?? '')
    .normalize('NFKC')
    .toLowerCase()
    .replace(/[\u30a1-\u30f6]/g, (c) => String.fromCharCode(c.charCodeAt(0) - 0x60))
    .replace(/[\u2010-\u2015\u2212\u30fc\uff0d\uff70]/g, '-')
    .replace(/\s+/g, ' ')
    .trim()

// Every word of the query has to be somewhere in the fields.
function hasAll(words, fields) {
  const text = forSearch(fields.join(' '))
  return words.every((w) => text.includes(w))
}

const wordsOf = (query) => forSearch(query).split(' ').filter(Boolean)

/** The units that match; toolById gives each unit's tool with its details. */
export function filterItems(items, toolById, { query, area, category, tag, status }) {
  const words = wordsOf(query)
  return items.filter((item) => {
    const d = toolById[item.toolId]?.details ?? {}
    const where = areaOfShelf(d.shelf)
    return (
      (!area || where?.id === area) &&
      (!category || d.category === category) &&
      (!tag || d.tag === tag) &&
      (!status || stateOf(item) === status) &&
      hasAll(words, [
        item.name,
        item.jan,
        item.location,
        d.code,
        d.regNo,
        d.model,
        d.category,
        d.shelf,
        shelfOf(d.shelf)?.name,
        where?.name,
        d.description,
        d.aliases,
      ])
    )
  })
}

/** The desks and machines of the map that match the words typed. The other
 *  filters are about tools only, so with one of them there are none. */
export function filterObjects({ query, area, category, tag, status }) {
  const words = wordsOf(query)
  if (!words.length || category || tag || status) return []
  return OBJECTS.filter((o) => {
    const where = areaAt(o)
    if (area && where?.id !== area) return false
    return hasAll(words, [o.id, o.label, OBJECT_TYPES[o.type], o.memo, FLOOR.name, where?.name])
  })
}
