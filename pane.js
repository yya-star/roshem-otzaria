'use strict'
const $ = id => document.getElementById(id)
const el = (tag, props = {}, ...kids) => {
  const node = Object.assign(document.createElement(tag), props)
  node.append(...kids.filter(k => k != null))
  return node
}
const helper = (name, params = {}) => ktavya.helper.call(name, params)
const pref = (key, value) => ktavya.settings.set(key, value).catch(() => notify('לא ניתן לשמור את ההעדפה.'))
const next = Logic.generation()
const state = {
  tab: 'read',
  mode: 'balanced',
  get live() {
    return this.mode !== 'eco'
  },
  pins: [],
  recent: [],
  history: false,
  vowels: true,
  quickInsert: false,
  size: 18,
  current: null,
  pick: null,
  systems: [],
  db: '',
  dest: '',
  listing: null
}
let toastTimer
function notify(msg) {
  $('toast').textContent = msg
  // Above the action area, whatever its height, so the reference being quoted stays visible
  $('toast').style.bottom = ($('actions').hidden ? 0 : $('actions').offsetHeight) + 8 + 'px'
  $('toast').hidden = false
  clearTimeout(toastTimer)
  toastTimer = setTimeout(() => ($('toast').hidden = true), 2900)
}
const reason = e => e?.message || String(e)
function run(fn) {
  return (...args) =>
    Promise.resolve()
      .then(() => fn(...args))
      .catch(e => notify(reason(e)))
}
const btn = (label, fn, cls = '') => el('button', { type: 'button', className: cls, onclick: run(fn) }, label)
const item = (title, fn, sub = '') => {
  const b = btn(title, fn, 'item')
  if (sub) b.append(el('small', {}, sub))
  return b
}
const hint = (str, error = false) => el('p', { className: error ? 'error' : 'hint' }, str)
const row = (...kids) => el('div', { className: 'row' }, ...kids)
let inserting = false
// The star lives in the title row, which is rebuilt with every page.
const pin = Object.assign(btn('☆', togglePin), { id: 'pin', title: 'שמירת המקור' })
function clearPick() {
  state.pick = null
  $('copy').disabled = $('insert').disabled = pin.disabled = true
  $('citation').textContent = 'לא נבחר מקטע'
  $('insert').title = ''
  $('reviewQuote').disabled = true
  $('part').textContent = $('excerpt').textContent = ''
  expandQuote(false)
}
let readingOnly = false
function setReading(enabled) {
  const main = document.querySelector('main')
  const at = main.scrollTop
  readingOnly = Boolean(enabled && state.current && state.tab === 'read')
  document.querySelector('header').hidden = readingOnly
  const button = $('reading')
  if (button) {
    button.textContent = readingOnly ? 'חזרה' : 'קריאה'
    button.title = readingOnly ? 'חזרה לחיפוש וללשוניות · Esc' : 'מצב קריאה מורחב'
    button.setAttribute('aria-pressed', String(readingOnly))
  }
  main.scrollTop = at
}
function tab(name) {
  if (readingOnly) setReading(false)
  openChoice(false)
  next()
  state.tab = name
  for (const s of document.querySelectorAll('main > section')) s.hidden = s.id !== name
  for (const b of document.querySelectorAll('[data-tab]')) {
    b.classList.toggle('active', b.dataset.tab === name)
    b.setAttribute('aria-pressed', String(b.dataset.tab === name))
  }
  $('opts').classList.toggle('active', name === 'settings')
  $('actions').hidden = name !== 'read' || !state.current
  document.querySelector('main').scrollTop = 0
}
function showRead(...nodes) {
  clearPick()
  state.current = null
  tab('read')
  $('read').replaceChildren(...nodes)
}
function connectionHint() {
  const info = el('small', { id: 'connectionHint' })
  info.textContent = ready
    ? state.bookCount + ' ספרים מחוברים · קריאה בלבד'
    : connecting
      ? 'בודק חיבור…'
      : 'הספרייה מנותקת'
  return info
}
function focusSearch() {
  state.retryQuery = ''
  home()
  $('q').focus()
}
const SAMPLES = ['שבת כג.', 'עירובין כד.', 'רש״י בראשית א, א', 'שו״ע יו״ד סימן קי']
function home() {
  state.retryQuery = ''
  $('q').value = ''
  showRead(
    el('h2', {}, 'פתיחת מקור'),
    connectionHint(),
    hint('הקלידו מראה מקום או שם ספר. בחיבור אפשר לסמן הפניה או להציב בה את הסמן.'),
    row(
      btn('מהסמן', fromCursor, 'primary'),
      btn('כל הספרים', () => catalog(''))
    ),
    el('h2', {}, 'חיפושים לדוגמה'),
    row(...SAMPLES.map(q => btn(q, () => search(q))))
  )
  if (!ready && !connecting) $('read').append(btn('חיבור לספרייה', () => tab('settings')))
  if (ready && state.resume) $('read').prepend(btn('חזרה אל ' + state.resume.ref, () => reopen(state.resume), 'resume'))
  if (state.pins.length)
    $('read').append(el('h2', {}, 'שמורים'), ...state.pins.slice(0, 5).map(p => item(p.ref, () => reopen(p))))
}
function navigate(name) {
  if (name === 'books' && !ready) return tab('settings')
  if (name === 'books') return catalog('')
  if (name === 'read' && !state.current) return home()
  tab(name)
  if (name === 'doc') {
    drawDoc()
  }
  if (name === 'pins') renderPins()
  // Back to the line that was being read, not to the top of the page
  if (name === 'read') $('read').querySelector('.focus')?.scrollIntoView({ block: 'center' })
}
for (const b of document.querySelectorAll('[data-tab]')) {
  b.onclick = run(() => navigate(b.dataset.tab))
}
$('backRead').onclick = () => navigate('read')
$('opts').onclick = () => (state.tab === 'settings' ? navigate('read') : tab('settings'))
$('badge').onclick = () => {
  $('db').scrollIntoView({ block: 'center' })
  $('db').focus()
}
$('q').oninput = () => {
  if (!$('q').value.trim()) return home()
  showRead(hint('לחצו Enter לחיפוש.'))
}
$('find').onsubmit = e => {
  e.preventDefault()
  if (!$('q').value.trim()) return focusSearch()
  run(search)($('q').value)
}
$('here').onclick = run(fromCursor)
function pinKey(p) {
  return p.title && p.ref ? JSON.stringify([p.title, p.ref]) : [p.book, p.line].join('|')
}
function bookmark(p) {
  const ref = Logic.space(
    p.lines.find(l => l.index === p.focus)?.ref || [p.title, p.heading].filter(Boolean).join(', ')
  )
  return {
    book: p.book,
    line: p.focus,
    ref,
    rawRef: p.lines.find(l => l.index === p.focus)?.ref,
    title: p.title
  }
}
function star() {
  const p = state.current
  if (!p) return
  const saved = state.pins.some(x => pinKey(x) === pinKey(state.pick?.location || bookmark(p)))
  pin.setAttribute('aria-pressed', String(saved))
  pin.textContent = saved ? '★' : '☆'
  pin.title = saved ? 'הסרה מהשמורים' : 'שמירת המקור'
  pin.setAttribute('aria-label', pin.title)
}
async function togglePin() {
  if (!state.current) return
  const p = state.pick?.location || bookmark(state.current),
    k = pinKey(p)
  const filtered = state.pins.filter(x => pinKey(x) !== k)
  const pins = filtered.length < state.pins.length ? filtered : [p, ...filtered]
  await ktavya.settings.set('pins', pins)
  state.pins = pins
  star()
  notify(pins.includes(p) ? 'המקור נשמר בלשונית ״שמורים״' : 'המקור הוסר מהשמורים')
}
function reopen(p) {
  if (!ready) return tab('settings')
  return openAt(p.book, p.line, p)
}
function renderPins() {
  $('saved').replaceChildren(
    ...state.pins.map(p =>
      row(
        item(p.ref, () => reopen(p), p.title),
        btn('הסרה', async () => {
          const pins = state.pins.filter(x => x !== p)
          await ktavya.settings.set('pins', pins)
          state.pins = pins
          renderPins()
          star()
        })
      )
    )
  )
  if (!state.pins.length) $('saved').append(hint('אפשר לשמור מקור בכוכב שבחלונית העיון.'))
  $('recent').replaceChildren(...state.recent.map(p => item(p.ref, () => reopen(p))))
  $('forget').hidden = !state.recent.length
  if (!state.history) $('recent').append(hint('אפשר להפעיל שמירת היסטוריה בהגדרות.'))
}
$('forget').onclick = run(async () => {
  await ktavya.settings.set('recent', [])
  state.recent = []
  renderPins()
})
async function openAt(book, line, saved = null, contextual = false, printedRef = '') {
  state.openRequest = {}
  showRead(hint('טוען מקור…'))
  $('q').value = ''
  const active = next()
  try {
    if (saved?.title) {
      try {
        const restored = await helper('restore', { title: saved.title, ref: saved.rawRef || saved.ref })
        if (!active()) return
        book = restored.book
        line = restored.line
      } catch (e) {
        if (!active()) return
        if (saved.rawRef) {
          showRead(
            hint(reason(e), true),
            btn('חיפוש מחדש', () => search(saved.ref))
          )
          return
        }
      }
    }
    const p = await helper('open', { book, line })
    if (!active()) return
    if (!p?.lines?.length) throw Error('לא נמצא טקסט במקום המבוקש.')
    if (printedRef && (p.focus !== line || p.lines.find(x => x.index === line)?.ref !== printedRef))
      throw Error('מראה המקום השתנה. חפשו מחדש.')
    p.printed = !!printedRef
    p.commentary ||= []
    if (!p.lines.some(l => l.index === p.focus)) {
      p.approximate = true
      if (saved) throw Error('המיקום השמור חסר במאגר. חפשו את ההפניה מחדש.')
      p.focus = p.lines[0].index
    }
    const current = bookmark(p)
    if (
      saved &&
      (Logic.normalize(current.ref) !== Logic.normalize(saved.ref) || (saved.title && saved.title !== p.title))
    ) {
      showRead(
        hint('הספרייה השתנתה. המיקום השמור אינו תואם עוד להפניה.', true),
        btn('חיפוש מחדש לפי ההפניה', () => search(saved.ref))
      )
      return
    }
    // A section title is navigation, not a sentence to quote.
    p.contextual = contextual
    const currentLine = p.lines.find(l => l.index === p.focus)
    if (
      !currentLine.ref &&
      Logic.normalize(plainText(currentLine.html)) === Logic.normalize(p.heading?.split(' · ').at(-1))
    ) {
      const first = p.lines.find(l => l.index > p.focus && l.ref)
      p.approximate = true
      if (first) p.focus = first.index
    }
    state.current = p
    if (p.lines.find(l => l.index === p.focus)?.ref) state.resume = bookmark(p)
    drawPage(p)
    systems().catch(() => {})
    if (state.history) {
      state.recent = [
        bookmark(p),
        ...state.recent.filter(x => pinKey(x) !== pinKey(state.pick?.location || bookmark(p)))
      ].slice(0, 20)
      pref('recent', state.recent)
    }
  } catch (e) {
    if (active()) showRead(hint(reason(e), true), btn('חיפוש חדש', home))
  }
}

function selectText(pick) {
  if (!pick?.text) return clearPick()
  state.pick = pick
  const noRef = !pick.ref
  const format = $('format')
  for (const option of format.options) option.disabled = noRef && option.value !== 'text'
  if (noRef && format.value !== 'text') {
    state.previousFormat = format.value
    format.value = 'text'
  } else if (!noRef && state.previousFormat) {
    format.value = state.previousFormat
    state.previousFormat = null
  }
  pin.disabled = noRef
  $('copy').disabled = false
  $('insert').disabled = inserting
  $('reviewQuote').disabled = false
  $('part').textContent = pick.partial ? 'בחירה מתוך ' : ''
  $('citation').textContent = pick.ref || 'ללא מראה מקום מדויק'
  $('reviewQuote').title = 'תצוגה לפני הוספה · ' + $('citation').textContent
  updateExcerpt()
  drawChoice()
  $('actions').hidden = state.tab !== 'read'
  star()
}
// Keep ordinary text selection when the shortcut is off. When it is on, the
// editor receives exactly one whole database segment, never a browser-selected word.
function quickGesture(event) {
  return (
    state.quickInsert &&
    event.button === 0 &&
    !event.altKey &&
    !event.ctrlKey &&
    !event.metaKey &&
    !event.shiftKey &&
    state.tab === 'read'
  )
}
function renderLines(lines, title, onSelect, focus) {
  const list = el('div', { className: 'lines' })
  const rows = lines.map(l => {
    const body = el('div', { className: 'content' }, cleanHTML(l.html || ''))
    if (!state.vowels) {
      const walker = document.createTreeWalker(body, NodeFilter.SHOW_TEXT)
      while (walker.nextNode()) walker.currentNode.nodeValue = Logic.plain(walker.currentNode.nodeValue)
    }
    const ref = Logic.space(l.ref)
    const label = ref ? el('small', { title: ref }, ref) : null
    const inline = label && ref.length <= 30 && !body.querySelector('h1,h2,h3,h4')
    const node = el('article', { tabIndex: 0, className: inline ? 'inlineRef' : '' }, label, body)
    list.append(node)
    return { body, node, ref, text: Logic.withoutNumber(sourceText(body), ref) }
  })
  function choose(i, withSelection) {
    const sel = window.getSelection()
    let pick = rows[i],
      first = i,
      last = i
    if (withSelection && sel?.rangeCount && !sel.isCollapsed && sel.toString().trim()) {
      const range = sel.getRangeAt(0)
      first = rows.findIndex(r => r.body.contains(range.startContainer))
      last = rows.findIndex(r => r.body.contains(range.endContainer))
      if (first < 0 || last < first) {
        clearPick()
        notify('בחרו טקסט בתוך מקור אחד.')
        return
      }
      const parts = []
      for (let n = first; n <= last; n++) {
        const part = document.createRange()
        part.selectNodeContents(rows[n].body)
        if (n === first) part.setStart(range.startContainer, range.startOffset)
        if (n === last) part.setEnd(range.endContainer, range.endOffset)
        parts.push(sourceText(part.cloneContents()))
      }
      pick = Logic.range(rows, first, last, parts.join(' '))
      if (pick) pick.partial = true
    }
    rows.forEach((r, j) => r.node.classList.toggle('focus', j >= first && j <= last))
    onSelect(first, list)
    if (rows[first].ref && state.current && !lines[first].book) state.resume = bookmark(state.current)
    if (pick) {
      const line = lines[first]
      pick.location = {
        book: line.book || state.current.book,
        line: line.index,
        ref: rows[first].ref,
        rawRef: line.ref,
        title: line.title || state.current.title
      }
    }
    selectText(pick)
  }
  rows.forEach((r, i) => {
    r.node.onmousedown = event => {
      if (event.detail === 2 && quickGesture(event)) event.preventDefault()
    }
    r.node.onmouseup = event => {
      if (event.button !== 0 || (event.detail >= 2 && quickGesture(event))) return
      choose(i, true)
    }
    r.node.ondblclick = event => {
      if (!quickGesture(event) || !r.node.isConnected || inserting) return
      event.preventDefault()
      window.getSelection()?.removeAllRanges()
      choose(i, false)
      if (!state.pick) return
      if (!r.ref) {
        notify('אין למקטע מראה מקום מדויק. להוספת הטקסט בלבד לחצו על ״הוספה״.')
        return
      }
      insertSelection().catch(error => notify(reason(error)))
    }
    r.node.onkeydown = e => {
      if (e.key === 'Enter' || e.key === ' ') {
        e.preventDefault()
        choose(i, false)
      }
    }
  })
  if (rows.length && focus >= 0) choose(focus, false)
  return list
}
function drawPage(p) {
  const nav = (label, line, title) =>
    Object.assign(
      btn(label, async () => {
        const keepReading = readingOnly
        const navigating = openAt(p.book, line)
        const request = state.openRequest
        await navigating
        if (keepReading && state.openRequest === request && state.current?.book === p.book) setReading(true)
      }),
      { disabled: line == null, title, ariaLabel: title }
    )
  const name = [p.title, p.heading].filter(Boolean).join(' · ')
  const contents = () => toc(p.book, p.title, p.focus)
  const title = el(
    'button',
    { type: 'button', className: 'title', title: name + ' · לתוכן העניינים', onclick: run(contents) },
    el('strong', {}, p.title, p.heading ? ' · ' + p.heading : '')
  )
  const picker = el('select', { className: 'comm-sel', title: 'בחירת מפרש', 'aria-label': 'בחירת מפרש' })
  const reading = btn('', () => setReading(!readingOnly), 'reading')
  reading.id = 'reading'
  const bar = row(
    nav('›', p.prev, 'הקודם'),
    title,
    nav('‹', p.next, 'הבא'),
    ...(p.commentary.length ? [picker] : []),
    pin,
    reading
  )
  bar.classList.add('bar')
  const notes = el('div', { className: 'comm' })
  let resetComments = () => {}
  const warning = el(
    'p',
    { className: 'notice', hidden: !p.approximate && !p.contextual && !p.printed },
    [
      p.printed ? 'המקור אותר לפי מראה המקום הרשום בספר.' : '',
      p.contextual ? 'הפניה לפי ההקשר. ודאו שזה המקום שהתכוונתם אליו.' : '',
      p.approximate ? 'מוצגת תחילת החלק. בחרו את שורת המקור הרצויה.' : ''
    ]
      .filter(Boolean)
      .join(' ')
  )
  const text = renderLines(
    p.lines,
    [p.title, p.heading].filter(Boolean).join(', '),
    i => {
      next()
      p.focus = p.lines[i].index
      resetComments()
    },
    p.lines.findIndex(l => l.index === p.focus)
  )
  resetComments = commentControls(p, text, picker, notes)
  const missing =
    !p.commentary.length && state.links === false
      ? [hint('אין בספרייה זו טבלאות קישור תקינות למפרשים. אפשר לחפש ספר בשם.')]
      : []
  $('read').replaceChildren(bar, warning, text, ...(p.commentary.length ? [notes] : missing))
  setReading(readingOnly)
  text.querySelector('.focus')?.scrollIntoView({ block: 'center' })
}
// The two selects hold the choice; the panel shows every option as a button, one click each.
function drawChoice() {
  for (const chips of document.querySelectorAll('.chips')) {
    const select = $(chips.dataset.for)
    chips.replaceChildren(
      ...[...select.options].map(o => {
        const chip = btn(
          o.text,
          () => {
            select.value = o.value
            select.onchange()
            openChoice(false)
            $(choiceSource).focus()
          },
          o.selected ? 'on' : ''
        )
        chip.disabled = o.disabled
        chip.setAttribute('aria-pressed', String(o.selected))
        return chip
      })
    )
  }
  const dest = $('dest').selectedOptions[0]
  const type = $('format').selectedOptions[0].text
  $('howText').textContent = type === 'מראה מקום בלבד' ? 'מראה מקום' : type
  $('how').title = 'סוג הציטוט · ' + type
  $('whereText').textContent = dest?.value ? dest.text.replace(/^ביאור · /, '') : 'לסמן'
  $('where').title = 'יעד ההוספה · ' + (dest?.text || 'במקום הסמן')
  $('where').setAttribute('aria-label', $('where').title)
  $('how').setAttribute('aria-label', $('how').title)
  $('where').classList.toggle('note', !!dest?.value)
  $('insert').setAttribute('aria-label', 'הוספה · ' + (dest?.text || 'במקום הסמן'))
}
let choiceSource = 'how'
function openChoice(open, source = choiceSource) {
  choiceSource = source
  $('choice').hidden = !open
  for (const id of ['how', 'where']) $(id).setAttribute('aria-expanded', String(open))
  $('choice').classList.toggle('destFirst', source === 'where')
  if (open) $('choice').scrollTop = 0
}
for (const id of ['how', 'where']) $(id).onclick = () => openChoice($('choice').hidden || choiceSource !== id, id)
document.addEventListener('mousedown', e => {
  if (!e.target.closest('#choice, #how, #where')) openChoice(false)
})
document.addEventListener('keydown', e => {
  if (e.key === 'Escape' && !$('choice').hidden) {
    openChoice(false)
    $(choiceSource).focus()
  } else if (e.key === 'Escape' && !$('excerpt').hidden) {
    expandQuote(false)
  } else if (e.key === 'Escape' && readingOnly) {
    setReading(false)
    $('reading')?.focus()
  }
})
// Ctrl+C on marked text follows the same checkbox as the copy button.
$('read').addEventListener('copy', e => {
  const text = window.getSelection()?.toString()
  if (!text || !$('plain').checked) return
  e.preventDefault()
  e.clipboardData.setData('text/plain', Logic.plain(text))
})
function expandQuote(expanded) {
  $('excerpt').hidden = !expanded
  $('reviewQuote').setAttribute('aria-expanded', String(expanded))
  $('reviewQuote').querySelector('.indicator').textContent = expanded ? 'סגירה' : 'תצוגה'
}
$('reviewQuote').onclick = () => expandQuote($('excerpt').hidden)
function updateExcerpt() {
  if (!state.pick) return
  const value = formatted()
  $('insert').title = value.slice(0, 600)
  $('excerpt').textContent = value
  $('excerpt').scrollTop = 0
}
function formatted() {
  if (!state.pick) throw Error('בחרו קטע לציטוט.')
  return Logic.quote(state.pick, $('format').value, $('plain').checked)
}
$('copy').onclick = run(async () => {
  const str = formatted()
  try {
    await navigator.clipboard.writeText(str)
  } catch {
    const temp = el('textarea', { value: str, readOnly: true })
    $('actions').append(temp)
    temp.select()
    if (!document.execCommand('copy')) {
      notify('לחצו Ctrl+C להעתקה.')
      temp.onblur = () => temp.remove()
      return
    }
    temp.remove()
  }
  notify($('plain').checked ? 'הועתק בלי ניקוד' : 'הועתק')
})
let systemsRevision = 0
async function systems(preferred) {
  const current = ++systemsRevision
  const all = await ktavya.doc.systems()
  if (current !== systemsRevision) return
  preferred ??= state.dest
  state.systems = all.filter(s => !s.nestedOnly)
  $('dest').replaceChildren(
    new Option('במקום הסמן', ''),
    ...state.systems.map(s => new Option('ביאור · ' + s.name, s.id))
  )
  if (state.systems.some(s => String(s.id) === preferred)) $('dest').value = preferred
  else if (preferred) {
    $('dest').append(new Option('יש לבחור יעד מחדש', preferred))
    $('dest').value = preferred
  }
  drawChoice()
}
async function insertSelection() {
  if (inserting || !state.pick) return
  if (state.dest && !$('dest').value) throw Error('יעד ההוספה עדיין אינו זמין. בדקו את מערכות הביאורים.')
  const text = formatted(),
    target = $('dest').value,
    pick = state.pick
  inserting = true
  $('insert').disabled = true
  try {
    let result
    if (target) {
      const all = await ktavya.doc.systems()
      const sys = all.find(s => String(s.id) === target && !s.nestedOnly)
      if (!sys) {
        // Keep a missing destination explicit. Never reroute a repeated click to the body.
        await systems(target)
        throw Error('מערכת הביאורים השתנתה. בחרו יעד מחדש.')
      }
      if (state.pick !== pick || state.tab !== 'read' || $('dest').value !== target)
        throw Error('הבחירה השתנתה. נסו שוב.')
      result = await ktavya.edit.insertNote(sys.id, text)
    } else if (typeof ktavya.edit.insertAfterSelection === 'function')
      result = await ktavya.edit.insertAfterSelection(text)
    else {
      if (await selectedText()) throw Error('יש בחירה פעילה. הציבו סמן כדי למנוע החלפת מילים.')
      if (state.pick !== pick || state.tab !== 'read' || $('dest').value !== target)
        throw Error('הבחירה השתנתה. נסו שוב.')
      result = await ktavya.edit.insertText(text)
    }
    if (result === false) throw Error('ההוספה נכשלה. הציבו סמן בחיבור.')
    notify(target ? 'נוסף כביאור' : 'נוסף לחיבור')
  } finally {
    inserting = false
    $('insert').disabled = !state.pick
  }
}
$('insert').onclick = run(insertSelection)
for (const id of ['dest', 'format', 'plain'])
  $(id).onchange = () => {
    const value = id === 'plain' ? $(id).checked : $(id).value
    if (id === 'dest') state.dest = value
    if (id !== 'dest') updateExcerpt()
    drawChoice()
    pref(id, value)
  }
function size(delta) {
  state.size = Math.min(34, Math.max(14, state.size + delta))
  document.documentElement.style.setProperty('--size', state.size + 'px')
  if (delta) pref('size', state.size)
}
$('larger').onclick = () => size(1)
$('smaller').onclick = () => size(-1)

function pages(root, getEntries, make) {
  root.replaceChildren()
  let offset = 0
  const more = () => {
    const entries = getEntries()
    const batch = entries.slice(offset, offset + 50)
    root.append(...batch.map(make))
    offset += batch.length
    if (offset < entries.length) {
      const b = btn('עוד תוצאות · ' + (entries.length - offset), () => {
        b.remove()
        more()
      })
      root.append(b)
    }
  }
  more()
}
let filterTimer
// near: a line in the book; the list opens on the page of its heading and marks it
async function showList(offset = 0, near) {
  clearTimeout(filterTimer)
  if (state.tab !== 'books' || !state.listing) return
  const { book, title } = state.listing
  const query = $('filter').value.trim()
  const active = next()
  $('results').replaceChildren(hint('טוען…'))
  try {
    const page = await helper(book ? 'toc' : 'catalog', { book, query, offset, near })
    if (!active()) return
    const { items, total } = page
    offset = page.offset ?? offset
    const back = btn('חזרה לספרים', () => catalog(state.listing.lastQuery, state.listing.lastOffset))
    const heading = el('h2', {}, title + ' · ' + total.toLocaleString('he-IL'))
    $('results').replaceChildren(...(book ? [back, heading] : [heading]))
    if (!items.length) {
      $('results').append(hint('אין התאמה. נסו לחפש לפי מילה מהכותרת או בדקו את מראה המקום.'))
      return
    }
    state.listing.offset = offset
    const end = offset + items.length
    const pager = () => {
      const nav = row()
      if (offset > 0) nav.append(btn('הקודמים', () => showList(Math.max(0, offset - 60))))
      if (total > items.length)
        nav.append(el('small', { className: 'grow' }, offset + 1 + '–' + end + ' מתוך ' + total))
      if (end < total) nav.append(btn('הבאים', () => showList(end)))
      return nav.children.length ? [nav] : []
    }
    $('results').append(...pager())
    const here = near == null ? null : items.findLast(x => x.line <= near)
    let current
    for (const x of items) {
      const action = book ? () => openAt(book, x.line) : () => toc(x.book, x.title)
      const entry = item(x.title, action)
      if (x.level > 1) entry.style.paddingInlineStart = Math.min(4, x.level - 1) * 12 + 5 + 'px'
      if (x === here) {
        current = entry
        entry.classList.add('here')
        entry.setAttribute('aria-current', 'true')
      }
      $('results').append(entry)
    }
    $('results').append(...pager())
    document.querySelector('main').scrollTop = 0
    current?.scrollIntoView({ block: 'center' })
  } catch (e) {
    if (active())
      $('results').replaceChildren(
        hint(reason(e), true),
        btn('הגדרות', () => tab('settings'))
      )
  }
}
$('filter').oninput = () => {
  next()
  clearTimeout(filterTimer)
  $('results').replaceChildren(hint('מסנן…'))
  filterTimer = setTimeout(() => showList(), 150)
}
$('catalog').onclick = run(() => catalog(''))
function catalog(query = '', offset = 0) {
  if (!ready) return tab('settings')
  $('q').value = ''
  tab('books')
  $('filter').value = query
  $('filter').placeholder = 'סינון לפי שם ספר'
  state.listing = { book: 0, title: query ? 'ספרים מתאימים' : 'ספרים' }
  return showList(offset)
}
function toc(book, title, near) {
  const lastQuery = state.listing?.book ? state.listing.lastQuery : $('filter').value
  const lastOffset = state.listing?.book ? state.listing.lastOffset : state.listing?.offset
  tab('books')
  state.listing = { book, title, lastQuery: lastQuery || '', lastOffset: lastOffset || 0 }
  $('filter').value = ''
  $('filter').placeholder = 'סינון בתוכן העניינים'
  return showList(0, near)
}
