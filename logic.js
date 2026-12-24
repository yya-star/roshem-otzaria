'use strict'
const Logic = (() => {
  const plain = s => String(s ?? '').replace(/[\u0591-\u05BD\u05BF\u05C1\u05C2\u05C4\u05C5\u05C7]/g, '')
  const space = s =>
    String(s ?? '')
      .replace(/\s+/g, ' ')
      .replace(/ ,/g, ',')
      .trim()
  const normalize = s =>
    space(
      plain(s)
        .replace(/[\u200e\u200f"'׳״”“’]/g, '')
        .replace(/[,־-]/g, ' ')
    ).toLowerCase()
  function variants(raw) {
    const text = space(raw),
      key = normalize(text)
    const out = new Set([text])
    const yd = key.match(/^(?:שוע )?(?:יוד|יורה דעה) (?:סימן )?([א-ת]{1,4})$/)
    if (yd) {
      const n = yd[1]
      out.add('שו"ע יו"ד סימן ' + (n.length === 1 ? n + "'" : n.slice(0, -1) + '"' + n.slice(-1)))
      out.add('שולחן ערוך יורה דעה סימן ' + n)
    }
    if (/^[א-ת ]{2,30} [א-ת]{1,4}$/.test(key)) out.add(text + '.')
    return [...out]
  }
  function quote(pick, mode, unpointed) {
    const text = unpointed ? plain(pick.text) : pick.text
    if (mode === 'text') return text
    if (!pick.ref) throw Error('אין מראה מקום מדויק. ניתן לבחור בציטוט בלבד.')
    return (mode === 'ref' ? '' : '״' + text + '״ ') + '(' + pick.ref + ')'
  }
  // "(א)" that opens a verse or a paragraph repeats the number that the reference already gives.
  function withoutNumber(text, ref) {
    const number = text.match(/^\(([א-ת]{1,4})\)\s+/)
    return number && ref.split(/,\s*/).at(-1) === number[1] ? text.slice(number[0].length) : text
  }
  function range(rows, start, end, text) {
    if (start > end) [start, end] = [end, start]
    const first = rows[start],
      last = rows[end]
    if (!first || !last || !space(text)) return null
    const ref =
      rows.slice(start, end + 1).every(r => r.ref) && first.ref && last.ref
        ? first.ref === last.ref
          ? first.ref
          : first.ref + ' – ' + last.ref
        : ''
    return { text: space(text), ref }
  }
  function near(refs, pos) {
    return refs.map(r => ({ r, d: Math.max(0, r.start - pos, pos - r.end) })).sort((a, b) => a.d - b.d)[0]?.r
  }
  function atCursor(refs, pos, text) {
    const inside = refs.find(r => r.start <= pos && pos < r.end)
    if (inside) return inside
    const list = refs
      .map(r => ({ r, gap: pos < r.start ? text.slice(pos, r.start) : text.slice(r.end, pos) }))
      .filter(({ gap }) => gap.length <= 8 && /^[\s.,;:()\[\]{}״׳\u200e\u200f]*$/.test(gap))
      .sort((a, b) => a.gap.length - b.gap.length)
    return list.length === 1 || list[0]?.gap.length < list[1]?.gap.length ? list[0].r : null
  }
  // Match the editor's UTF-16 offsets before normalizing whitespace or Hebrew points.
  // Only a short excerpt survives the scan. Avoid cutting through a word at the edges.
  function snippet(text, start, end) {
    if (!Number.isInteger(start) || !Number.isInteger(end) || start < 0 || end <= start || end > text.length)
      return null
    const radius = 54
    let left = Math.max(0, start - radius),
      right = Math.min(text.length, end + radius)
    if (left && !/\s/.test(text[left - 1])) {
      const gap = text.slice(left, start).search(/\s/)
      if (gap >= 0 && gap < 18) left += gap + 1
    }
    if (right < text.length && !/\s/.test(text[right])) {
      const tail = text.slice(end, right).match(/\s\S{0,17}$/)
      if (tail) right = end + tail.index
    }
    if (left && /[\uDC00-\uDFFF]/.test(text[left])) left--
    if (right < text.length && /[\uDC00-\uDFFF]/.test(text[right])) right++
    const clean = s => s.replace(/\s+/g, ' ')
    return {
      before: (left ? '… ' : '') + clean(text.slice(left, start)).trimStart(),
      match: clean(text.slice(start, end)),
      after: clean(text.slice(end, right)).trimEnd() + (right < text.length ? ' …' : '')
    }
  }
  function filter(items, query) {
    const terms = normalize(query).split(' ').filter(Boolean)
    return items.filter(item => terms.every(t => item.key.includes(t)))
  }
  function generation() {
    let id = 0
    return () => {
      const current = ++id
      return () => current === id
    }
  }
  return { plain, space, normalize, variants, quote, withoutNumber, range, near, atCursor, snippet, filter, generation }
})()
if (typeof module !== 'undefined' && module.exports) module.exports = Logic
