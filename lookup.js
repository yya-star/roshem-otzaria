'use strict'
// All entry points go through the same resolution policy, including document marks.
async function scanText(text) {
  const result = await helper('inspect', { paras: [{ key: 'q', text }], offline: !ready })
  return result?.[0]?.refs || []
}
function hitTitle(r) {
  return r.pending ? 'לבדיקה · ' + r.label : (r.context ? r.label + ' ← ' : '') + Logic.space(r.ref)
}
function openHit(r) {
  if (!ready && r.label) state.retryQuery ||= r.label
  $('q').value = ''
  if (!r.pending && r.book && ready) return openAt(r.book, r.line, null, r.context)
  showRead(
    el('h2', {}, r.label || r.ref),
    hint(
      ready
        ? 'זוהתה הפניה, אך לא נמצאה התאמה ודאית במאגר. בדקו את שם הספר והמספר.'
        : 'זוהתה הפניה לפי הנוסח בלבד. יש לחבר ספרייה כדי לאמת אותה.',
      true
    ),
    row(
      btn('עריכת החיפוש', () => {
        home()
        $('q').value = r.label || r.ref
        $('q').focus()
        $('q').select()
      }),
      ready ? btn('ספרים', () => catalog('')) : btn('הגדרות', () => tab('settings'))
    )
  )
}
function showChoices(hits) {
  $('q').value = ''
  showRead(el('h2', {}, 'בחירת הפניה'), ...hits.map(r => item(hitTitle(r), () => openHit(r))))
}
const SHORT = { תוס: 'תוספות' }
const namesCommentary = (name, title, base) => {
  const full = Logic.normalize(title.replace(/ על .*$/, ''))
  return full === name || full === name + ' ' + Logic.normalize(base)
}
// "רש"י בראשית א א": the words before the place name a commentary on it.
async function commentaryOn(query, active) {
  const words = query.split(' ')
  for (let n = 1; n <= 3 && words.length - n >= 2; n++) {
    const key = Logic.normalize(words.slice(0, n).join(' '))
    const name = SHORT[key] || key
    for (const variant of Logic.variants(words.slice(n).join(' '))) {
      const hits = await scanText(variant)
      if (!active()) return null
      if (hits.length !== 1 || hits[0].pending || !hits[0].book) continue
      const page = await helper('open', { book: hits[0].book, line: hits[0].line })
      if (!active()) return null
      const found = page?.commentary?.find(c => namesCommentary(name, c.title, page.title))
      if (found) return { hit: hits[0], book: found.book }
      break
    }
  }
  return null
}
async function openCommentary({ hit, book }) {
  const pendingOpen = openHit(hit)
  const opening = state.openRequest
  await pendingOpen
  if (opening !== state.openRequest || state.tab !== 'read' || state.current?.book !== hit.book) return
  const picker = $('read').querySelector('.comm-sel')
  if (!picker) return
  picker.value = String(book)
  if (picker.value) await picker.onchange()
}
async function search(raw) {
  const query = Logic.space(raw)
  if (!query) return home()
  state.retryQuery = ready ? '' : query
  showRead(hint('מחפש…'))
  const active = next()
  try {
    let unresolved
    for (const variant of Logic.variants(query)) {
      const hits = await scanText(variant)
      if (!active()) return
      if (hits.length > 1) return showChoices(hits)
      if (hits.length === 1) {
        if (!hits[0].pending) {
          const named = ready ? await commentaryOn(query, active) : null
          if (!active()) return
          return named?.hit.book === hits[0].book ? openCommentary(named) : openHit(hits[0])
        }
        unresolved ||= hits[0]
      }
    }
    if (ready && query.length <= 140 && query.includes(' ')) {
      const result = await helper('printed', { query })
      if (!active()) return
      if (result?.ambiguous) {
        $('q').value = ''
        return showRead(
          hint('נמצאה יותר מהתאמה אחת. בחרו ספר ומקום בתוכן העניינים.', true),
          btn('כל הספרים', () => catalog(''))
        )
      }
      if (result?.book && result.ref) return openAt(result.book, result.line, null, false, result.ref)
    }
    const named = ready ? await commentaryOn(query, active) : null
    if (!active()) return
    if (named) return openCommentary(named)
    if (unresolved) return openHit(unresolved)
    if (!ready)
      return showRead(
        hint('הספרייה מנותקת. אפשר לסרוק הפניות בלשונית ״בחיבור״.'),
        btn('הגדרות', () => tab('settings'))
      )
    // One matching book: straight to its contents, without a list of one
    const found = await helper('catalog', { book: 0, query, offset: 0 })
    if (!active()) return
    if (found.total === 1) return toc(found.items[0].book, found.items[0].title)
    return catalog(query)
  } catch (e) {
    if (active())
      showRead(
        hint(reason(e), true),
        btn('הגדרות', () => tab('settings'))
      )
  }
}

async function selectedText() {
  const doc = ktavya.doc
  const fn = doc.selectedText || doc.selection
  if (typeof fn !== 'function') {
    if (typeof doc.context !== 'function') return ''
    const ctx = await doc.context(200)
    const text = ctx?.selected || ctx?.selection?.text || (typeof ctx?.selection === 'string' ? ctx.selection : '')
    return String(text || '')
      .trim()
      .slice(0, 2500)
  }
  const selection = await fn.call(doc)
  return String(typeof selection === 'string' ? selection : selection?.text || '')
    .trim()
    .slice(0, 2500)
}
async function fromCursor() {
  showRead(hint('מאתר הפניה…'))
  const active = next()
  try {
    const selected = await selectedText().catch(() => '')
    if (!active()) return
    if (selected) return search(selected)
    const cur = await ktavya.doc.cursor().catch(() => null)
    let text = cur ? await ktavya.doc.paragraph(cur.para).catch(() => '') : '',
      pos = cur?.offset
    if (!text) {
      const ctx = await ktavya.doc.context(200)
      if (!active()) return
      if (ctx.selected || ctx.selection?.text) return search(ctx.selected || ctx.selection.text)
      text = ctx.before + ctx.after
      pos = ctx.before.length
    }
    const hits = await scanText(text)
    if (!active()) return
    const hit = Logic.atCursor(hits, pos, text)
    if (hit) return openHit(hit)
    if (hits.length) return showChoices(hits)
    showRead(hint('לא נמצאה הפניה צמודה לסמן. אפשר להקליד הפניה בשורת החיפוש.'))
  } catch (e) {
    if (active()) showRead(hint(reason(e), true))
  }
}
