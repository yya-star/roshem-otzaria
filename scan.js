'use strict'
// Keep the index in the pane. The host can optionally accept paragraph-level patches.
const modes = {
  eco: 'חסכוני · אין סריקה אוטומטית. לחצו על ״סריקה מלאה״ כשתרצו לבדוק את החיבור.',
  balanced: 'מאוזן · זיהוי מהיר בזמן הכתיבה. לסקירת הפניות מורכבות לחצו על ״סריקה מלאה״.',
  advanced: 'מתקדם · זיהוי מורחב בזמן הכתיבה, כולל הפניות המשך והצעות לבדיקה.'
}
let refs = new Map(),
  order = [],
  origins = new Map(),
  positions = new Set()
let pending = new Set(),
  full = false,
  manual = false,
  busy = false,
  timer,
  revision = 0
let ready = false,
  connecting = true,
  due = false,
  working = null,
  patchSupported = true
let sequence = 0,
  lastScan = '',
  markQueue = Promise.resolve()
const stillCurrent = (key, r) =>
  !full && !working?.all && !working?.keys.has(key) && !pending.has(key) && refs.get(key)?.includes(r)
function showMode() {
  if (!$('mode').disabled) $('mode').value = state.mode
  $('modeInfo').textContent = modes[state.mode]
  $('scanInfo').textContent = lastScan || modes[state.mode]
}
function resetScan() {
  revision++
  clearTimeout(timer)
  full = manual = due = false
  pending.clear()
  refs.clear()
  drawDoc.rows = []
  order = []
  positions.clear()
  origins.clear()
  lastScan = ''
  $('hits').replaceChildren()
  $('count').textContent = ''
  showMode()
}
// Serialize editor writes so a delayed reply cannot restore marks after a mode switch.
function writeMarks(task) {
  const operation = markQueue.then(task)
  markQueue = operation.catch(() => {})
  return operation
}
async function scanBatch(paras, rev, deep) {
  const out = new Map()
  for (let i = 0; i < paras.length; i += 150) {
    if (rev !== revision) return
    const part = paras.slice(i, i + 150).filter(p => /[א-ת]/.test(p.text))
    if (!part.length) continue
    // Equal strings in one batch share recognition only. All positions, origins
    // and marks belong to the original paragraphs, including repeated notes.
    const unique = new Map()
    for (const { key, text } of part) if (!unique.has(text)) unique.set(text, { key, text })
    const rows = await helper(deep ? 'inspect' : 'scan', { paras: [...unique.values()], offline: !ready })
    if (rev !== revision) return
    const results = new Map((rows || []).map(r => [r.key, r.refs]))
    for (const p of part) {
      const found = results.get(unique.get(p.text).key)
      if (!found?.length) continue
      const list = found.map(hit => {
        const snippet = Logic.snippet(p.text, hit.start, hit.end)
        const r = {
          ...hit,
          label: hit.label || snippet?.match || hit.ref,
          snippet,
          origin: p.origin || '',
          light: !deep
        }
        r.mark = {
          para: p.key,
          start: r.start,
          end: r.end,
          id: p.key + '|' + ++sequence,
          style: r.pending ? 'dashed' : 'dotted',
          title: hitTitle(r)
        }
        return r
      })
      out.set(p.key, list)
    }
  }
  return out
}

async function updateMarks(keys = null, rev = revision) {
  if (state.tab === 'doc') drawDoc()
  if (!state.live) return
  await writeMarks(async () => {
    if (revision !== rev || !state.live) return
    if (keys && patchSupported && typeof ktavya.marks.patch === 'function') {
      const changes = keys.map(para => ({ para, marks: (refs.get(para) || []).map(r => r.mark) }))
      try {
        if ((await ktavya.marks.patch(changes)) !== false) return
      } catch {
        /* A previous host may not support replace-by-paragraph. */
      }
      patchSupported = false
    }
    if (revision !== rev) return
    const marks = []
    for (const list of refs.values()) for (const r of list) marks.push(r.mark)
    try {
      await ktavya.marks.set(marks)
    } catch (error) {
      if (!marks.some(m => m.style === 'dashed')) throw error
      await ktavya.marks.set(marks.filter(m => m.style === 'dotted'))
    }
  })
}
function indexOrder(paras) {
  order = paras.map(p => p.key)
  positions = new Set(order)
  origins = new Map(paras.filter(p => p.origin).map(p => [p.key, p.origin]))
}
async function readChanges(keys, rev) {
  // Structural changes may delete, move or add records. Refresh order once.
  if (keys.length <= 24 && keys.every(key => positions.has(key))) {
    const paras = []
    for (const key of keys) {
      if (rev !== revision) return []
      try {
        const text = await ktavya.doc.paragraph(key)
        if (typeof text === 'string') paras.push({ key, text, origin: origins.get(key) })
      } catch {
        /* Verify deletion against the current index. */
      }
    }
    if (paras.length === keys.length) return paras
  }
  const current = await ktavya.doc.paragraphs()
  if (rev !== revision) return []
  const changed = new Set(keys)
  // Also cover a simultaneous insertion/deletion if a host reported just one side.
  const now = new Set(current.map(p => p.key))
  for (const k of order) if (!now.has(k)) changed.add(k)
  for (const p of current)
    if (!positions.has(p.key) || origins.get(p.key) !== (p.origin || undefined)) changed.add(p.key)
  indexOrder(current)
  keys.length = 0
  for (const k of changed) keys.push(k)
  return current.filter(p => changed.has(p.key))
}
async function processScans() {
  due = true
  if (connecting || busy) return
  busy = true
  try {
    while (due && !connecting && (pending.size || full) && (state.live || manual)) {
      const rev = revision,
        all = full,
        explicit = manual,
        keys = [...pending]
      const deep = explicit || state.mode === 'advanced' || !ready
      due = full = manual = false
      pending.clear()
      working = { all, keys: new Set(keys) }
      try {
        const paras = all ? await ktavya.doc.paragraphs() : await readChanges(keys, rev)
        if (rev !== revision) continue
        const out = await scanBatch(paras, rev, deep)
        if (rev !== revision || !out) continue
        if (all) {
          indexOrder(paras)
          refs = out
        } else {
          for (const k of keys) refs.delete(k)
          for (const [k, v] of out) refs.set(k, v)
        }
        // Edits received while a batch was running are already scheduled.
        // Never publish a result for an outdated version of those paragraphs.
        for (const k of pending) refs.delete(k)
        working = null
        lastScan = explicit
          ? 'הסריקה המלאה הסתיימה. ' + modes[state.mode]
          : !ready
            ? 'אין חיבור לספרייה. ההפניות ממתינות לאימות.'
            : modes[state.mode]
        showMode()
        await updateMarks(all ? null : keys, rev)
      } catch (e) {
        if (rev !== revision) continue
        // No prior result is safe to use after a failed scan.
        patchSupported = false
        if (all) refs.clear()
        else for (const k of keys) refs.delete(k)
        if (state.live) await writeMarks(() => ktavya.marks.clear()).catch(() => {})
        if (state.tab === 'doc') drawDoc()
        $('status').textContent = reason(e)
        $('count').textContent = 'הסריקה נכשלה · ' + reason(e)
      } finally {
        working = null
      }
    }
  } finally {
    busy = false
  }
}
function queueScan(all = false, force = false, keys = [], explicit = false) {
  if (!state.live && !explicit) return
  if (all) {
    revision++
    full = true
    pending.clear()
  } else for (const k of keys) pending.add(k)
  manual ||= explicit
  due = false
  clearTimeout(timer)
  timer = setTimeout(processScans, force ? 0 : 500)
}
function requestFull() {
  $('count').textContent = 'סורק…'
  $('scanInfo').textContent = 'סריקה מלאה של החיבור'
  queueScan(true, true, [], true)
}
async function openDocumentHit(key, r) {
  if (!stillCurrent(key, r)) return notify('החיבור השתנה. המתינו לסיום הסריקה.')
  if (!r.light) return openHit(r)
  // Recheck lightweight matches against the entire paragraph before opening.
  const active = next()
  const text = await ktavya.doc.paragraph(key)
  if (!active() || !stillCurrent(key, r)) return
  const hits = await scanText(text)
  if (!active() || !stillCurrent(key, r)) return
  const overlaps = hits.filter(h => h.start < r.end && h.end > r.start)
  if (overlaps.length === 1) return openHit(overlaps[0])
  if (overlaps.length > 1) return showChoices(overlaps)
  return openHit({ ...r, pending: true, book: 0 })
}
let reviewOnly = false
$('review').onclick = () => {
  reviewOnly = true
  drawDoc()
}
$('every').onclick = () => {
  reviewOnly = false
  drawDoc()
}
function drawDoc() {
  $('review').classList.toggle('primary', reviewOnly)
  $('every').classList.toggle('primary', !reviewOnly)
  const terms = Logic.normalize($('docFilter').value).split(' ').filter(Boolean)
  const found = []
  let pendingCount = 0
  for (const para of order) {
    const list = refs.get(para)
    if (!list) continue
    for (const r of list) {
      if (reviewOnly && !r.pending) continue
      if (terms.length) {
        r.filterText ??= Logic.normalize([r.ref, r.label, r.origin, r.snippet?.before, r.snippet?.after].join(' '))
        if (!terms.every(term => r.filterText.includes(term))) continue
      }
      if (r.pending) pendingCount++
      found.push(r)
    }
  }
  $('count').textContent = found.length + ' מראי מקומות · ' + pendingCount + ' לבדיקה'
  // Keep already rendered rows when an edit only affects off-screen matches.
  drawDoc.rows = found
  const visible = $('hits').querySelectorAll('.item')
  if (visible.length && found.length === drawDoc.total && [...visible].every((el, i) => el.hit === found[i])) return
  drawDoc.total = found.length
  const main = document.querySelector('main')
  const top = main.scrollTop
  pages(
    $('hits'),
    () => drawDoc.rows,
    r => {
      const para = r.mark.para
      const jump = btn('מעבר', () =>
        stillCurrent(para, r) ? ktavya.doc.goto(para, r.start) : notify('החיבור השתנה. המתינו לסיום הסריקה.')
      )
      jump.title = 'מעבר להפניה בחיבור'
      const link = item(hitTitle(r), () => openDocumentHit(para, r))
      link.hit = r
      link.classList.toggle('pending', !!r.pending)
      if (r.snippet) {
        const { before, match, after } = r.snippet
        const excerpt = el('small', { className: 'surrounding', dir: 'rtl' })
        if (r.origin) excerpt.append(el('b', {}, r.origin + ' · '))
        excerpt.append(before, el('mark', {}, match), after)
        link.append(excerpt)
      }
      const entry = row(link, jump)
      const preview = el('small', { className: 'preview', hidden: true })
      entry.append(preview)
      let hoverTimer,
        token = 0
      link.onfocus = link.onmouseenter = () => {
        const key = ++token
        clearTimeout(hoverTimer)
        hoverTimer = setTimeout(async () => {
          if (r.pending || state.tab !== 'doc' || !entry.isConnected) return
          try {
            const page = await helper('open', { book: r.book, line: r.line })
            const at = page?.lines?.find(l => l.index === page.focus)
            const line = at?.ref ? at : page?.lines?.find(l => l.index > page.focus && l.ref) || at
            if (key === token && line?.html && entry.isConnected) {
              preview.textContent = (at?.ref ? '' : 'תחילת החלק · ') + plainText(line.html).slice(0, 300)
              preview.hidden = false
            }
          } catch {
            /* opening the reference explicitly reports the error */
          }
        }, 420)
      }
      link.onblur = link.onmouseleave = () => {
        clearTimeout(hoverTimer)
        token++
        preview.hidden = true
      }
      return entry
    }
  )
  main.scrollTop = top
}
$('docFilter').oninput = drawDoc
$('scan').onclick = requestFull
ktavya.on('change', ch => {
  if (!state.live) {
    if (refs.size || working || manual || order.length) {
      resetScan()
      $('count').textContent = 'החיבור השתנה. לחצו על ״סריקה מלאה״.'
    }
    return
  }
  queueScan(!!ch.all, false, ch.paragraphs || [])
})
ktavya.on(
  'mark',
  run(async ({ id }) => {
    const k = String(id),
      i = k.lastIndexOf('|'),
      key = k.slice(0, i)
    const r = refs.get(key)?.find(r => r.mark.id === id)
    if (!r) return
    ktavya.ui.openPane()
    if (!stillCurrent(key, r)) return notify('החיבור השתנה. המתינו לסיום הסריקה.')
    await openDocumentHit(key, r)
  })
)
ktavya.on(
  'command',
  run(async ({ id }) => {
    if (id === 'rescan') {
      ktavya.ui.openPane()
      tab('doc')
      return requestFull()
    }
    ktavya.ui.openPane()
    if (id === 'open-here') return fromCursor()
    if (id === 'search') {
      home()
      $('q').focus()
    }
  })
)
async function connect() {
  connecting = true
  ready = false
  resetScan()
  next()
  state.listing = state.resume = null
  state.links = null
  await writeMarks(() => ktavya.marks.clear()).catch(() => {})
  $('badge').textContent = 'בודק חיבור…'
  $('details').textContent = ''
  $('badge').classList.remove('ok')
  try {
    await helper('config', { dbPath: state.db })
    const status = await helper('status')
    state.bookCount = status.books.toLocaleString('he-IL')
    state.links = status.links
    $('status').textContent = state.bookCount + ' ספרים · ' + (status.db || state.db || 'אוצריא')
    $('details').textContent = [
      status.manual ? 'בחירה ידנית' : 'זיהוי אוטומטי',
      'קריאה בלבד',
      status.compressed ? 'טקסט בטבלה נפרדת' : 'טקסט בשורות',
      status.indexed ? 'מפתח הפניות זמין' : 'חסר מפתח הפניות. החיפוש עשוי להיות חלקי.',
      !status.contents ? 'חסר תוכן עניינים.' : '',
      !status.links ? 'חסרות טבלאות קישור למפרשים.' : ''
    ]
      .filter(Boolean)
      .join(' · ')
    $('badge').textContent = 'אוצריא מחוברת · ' + state.bookCount + ' ספרים'
    $('badge').classList.add('ok')
    $('badge').title = $('status').textContent
    ready = true
    if ($('connectionHint')) $('connectionHint').replaceWith(connectionHint())
    if (state.live) queueScan(true, true)
  } catch (e) {
    ready = false
    $('badge').textContent = 'סריקה בלבד'
    $('badge').title = 'ההפניות עדיין לא אומתו מול ספרייה'
    $('status').textContent = reason(e)

    if (state.tab !== 'settings')
      showRead(
        hint(reason(e), true),
        row(
          btn(
            'בחירת seforim.db',
            () => {
              tab('settings')
              $('pick').click()
            },
            'primary'
          ),
          btn('הדבקת נתיב', () => {
            tab('settings')
            $('db').focus()
          }),
          btn('הגדרות', () => tab('settings'))
        )
      )
    if (state.live) queueScan(true, true)
    throw e
  } finally {
    connecting = false
  }
}
$('db').onkeydown = e => {
  if (e.key === 'Enter' && !e.isComposing) {
    e.preventDefault()
    $('save').click()
  }
}
$('pick').onclick = run(async () => {
  $('pick').disabled = true
  try {
    const path = await helper('pick')
    if (path && state.tab === 'settings') {
      $('db').value = path
      await $('save').onclick()
    }
  } finally {
    $('pick').disabled = false
  }
})
$('auto').onclick = () => {
  $('db').value = ''
  $('save').click()
}
$('save').onclick = run(async () => {
  if ($('save').disabled) return
  $('save').disabled = $('auto').disabled = $('pick').disabled = true
  $('dbError').hidden = true
  const before = {
    db: state.db,
    history: state.history,
    vowels: state.vowels,
    recent: state.recent,
    ready
  }
  try {
    state.db = $('db').value.trim()
    state.history = $('history').checked
    state.vowels = $('vowels').checked
    if (!state.history) state.recent = []
    state.current = null
    clearPick()
    $('read').replaceChildren()
    await connect()
    await Promise.all(
      Object.entries({
        dbPath: state.db,
        history: state.history,
        vowels: state.vowels,
        recent: state.recent
      }).map(([k, v]) => ktavya.settings.set(k, v))
    )
    const retry = state.retryQuery
    state.retryQuery = ''
    if (retry) await search(retry)
    else home()
    notify('הספרייה חוברה · ' + state.bookCount + ' ספרים')
  } catch (e) {
    if (!ready && before.ready) {
      state.db = before.db
      state.history = before.history
      state.vowels = before.vowels
      state.recent = before.recent
      $('history').checked = state.history
      $('vowels').checked = state.vowels
      await connect()
      $('dbError').textContent = reason(e) + ' החיבור הקודם נשמר.'
      $('dbError').hidden = false
    }
    throw e
  } finally {
    $('save').disabled = $('auto').disabled = $('pick').disabled = false
  }
})
// The display of vowels needs no new connection to the library, so it changes at once.
$('vowels').onchange = run(async () => {
  state.vowels = $('vowels').checked
  await ktavya.settings.set('vowels', state.vowels)
  if (state.current) drawPage(state.current)
})
function applyQuickInsert(enabled) {
  state.quickInsert = enabled
  $('quickInsert').checked = enabled
}
$('quickInsert').onchange = run(async () => {
  const checkbox = $('quickInsert')
  const enabled = checkbox.checked
  checkbox.disabled = true
  try {
    await ktavya.settings.set('quickInsert', enabled)
    applyQuickInsert(enabled)
    notify(enabled ? 'לחיצה כפולה תוסיף מקטע שלם' : 'הוספה בלחיצה כפולה כובתה')
  } catch (error) {
    checkbox.checked = state.quickInsert
    throw error
  } finally {
    checkbox.disabled = false
  }
})
$('mode').onchange = run(async () => {
  const select = $('mode'),
    mode = select.value
  if (mode === state.mode || !Object.hasOwn(modes, mode)) return
  select.disabled = true
  try {
    await ktavya.settings.set('scanMode', mode)
    state.mode = mode
    resetScan()
    await writeMarks(() => ktavya.marks.clear())
    if (state.live && !connecting) queueScan(true, true)
    notify('מצב הזיהוי נשמר')
  } finally {
    select.disabled = false
    showMode()
  }
})
async function init() {
  const keys = [
    'dbPath',
    'live',
    'scanMode',
    'pins',
    'recent',
    'history',
    'vowels',
    'size',
    'format',
    'dest',
    'plain',
    'quickInsert'
  ]
  const s = Object.fromEntries(await Promise.all(keys.map(async k => [k, await ktavya.settings.get(k)])))
  state.mode = Object.hasOwn(modes, s.scanMode) ? s.scanMode : s.live === false ? 'eco' : 'balanced'
  showMode()
  applyQuickInsert(s.quickInsert === true)
  state.db = $('db').value = s.dbPath || ''
  state.history = $('history').checked = !!s.history
  state.vowels = $('vowels').checked = s.vowels !== false
  state.pins = Array.isArray(s.pins) ? s.pins : []
  state.recent = state.history && Array.isArray(s.recent) ? s.recent : []
  state.dest = s.dest || ''
  $('plain').checked = !!s.plain
  $('format').value = s.format || 'both'
  drawChoice()
  state.size = Number(s.size) || 18
  size(0)
  home()
  await systems().catch(() => {})
  try {
    await connect()
  } catch (e) {
    if (!state.db) return
    const old = state.db
    state.db = ''
    try {
      await connect()
      $('db').value = ''
      $('status').textContent = 'הנתיב ששמרתם אינו זמין. נמצא מאגר חלופי בזיהוי אוטומטי. ' + $('status').textContent
      tab('settings')
    } catch {
      state.db = old
      $('status').textContent = reason(e)
    }
  }
}
run(init)()
