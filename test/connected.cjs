// Run the installed UI scripts against the compiled Go server. Only the editor's host API is simulated.
const { JSDOM } = require('jsdom')
const path = require('node:path'),
  fs = require('node:fs'),
  assert = require('node:assert/strict')
const cp = require('node:child_process'),
  readline = require('node:readline')
const root = path.resolve(__dirname, '..')
const exe = path.resolve(process.argv[2]),
  db = path.resolve(process.argv[3])
const proc = cp.spawn(exe, [], { stdio: ['pipe', 'pipe', 'inherit'] })
let n = 0
const pending = new Map(),
  calls = [],
  edits = [],
  events = {},
  prefs = { dbPath: db }
const sample = [
  { key: 'a', text: 'שבת כה' },
  { key: 'b', text: 'הקדמה 📚 יוד כג לסיום <img>', origin: 'ביאור · ניסוי' }
]
let marks = []
const replies = readline.createInterface({ input: proc.stdout })
replies.on('line', line => {
  const r = JSON.parse(line),
    fn = pending.get(r.id)
  if (!fn) throw Error('Unknown response')
  pending.delete(r.id)
  r.error ? fn.reject(new Error(r.error)) : fn.resolve(r.result)
})
function call(method, params = {}) {
  calls.push({ method, params })
  return new Promise((resolve, reject) => {
    const id = ++n
    pending.set(id, { resolve, reject })
    proc.stdin.write(JSON.stringify({ id, method, params }) + '\n')
  })
}
const dom = new JSDOM(fs.readFileSync(path.join(root, 'index.html'), 'utf8'), { runScripts: 'outside-only' })
const w = dom.window,
  d = w.document,
  by = id => d.getElementById(id)
w.HTMLElement.prototype.scrollIntoView = function () {}
const sleep = t => new Promise(r => setTimeout(r, t))
let hold = false
w.ktavya = {
  on: (k, f) => (events[k] = f),
  ui: { openPane() {} },
  settings: {
    async get(k) {
      return prefs[k]
    },
    async set(k, v) {
      prefs[k] = v
    }
  },
  helper: {
    async call(k, p) {
      const v = await call(k, p)
      if (hold && (k === 'printed' || (k === 'open' && p.book === 1))) await sleep(120)
      return v
    }
  },
  marks: {
    async set(m) {
      marks = m
    },
    async clear() {
      marks = []
    }
  },
  doc: {
    async systems() {
      return [
        { id: 'one', name: 'א' },
        { id: 'two', name: 'ב' }
      ]
    },
    async paragraphs() {
      return sample
    },
    async paragraph(key) {
      return sample.find(p => p.key === key).text
    },
    async cursor() {
      return { para: 'a', offset: 2 }
    },
    async goto() {}
  },
  edit: {
    async insertText(t) {
      edits.push(t)
    },
    async insertNote(id, t) {
      edits.push([id, t])
    }
  }
}
const vm = require('node:vm')
const runScript = source => vm.runInContext(source, dom.getInternalVMContext())
for (const s of d.scripts) runScript(fs.readFileSync(path.join(root, s.getAttribute('src')), 'utf8'))
runScript('window.test={search,openAt,fromCursor,navigate,catalog,toc,showList,state}')
const wait = async f => {
  for (let k = 0; k < 300; k++) {
    if (f()) return
    await sleep(12)
  }
  throw Error('Timeout: ' + f + ' ' + by('status').textContent)
}
async function suite() {
  await wait(() => marks.length === 2)
  const api = w.test
  assert.equal(api.state.mode, 'balanced')
  assert(calls.some(c => c.method === 'scan'))
  assert(!calls.some(c => c.method === 'inspect'))
  await events.mark({ id: marks[0].id })
  assert.equal(api.state.current.book, 1)
  assert(calls.some(c => c.method === 'inspect'))
  const mode = async v => {
    by('mode').value = v
    await by('mode').onchange()
    assert.equal(prefs.scanMode, v)
  }
  console.log('PASS balanced by default, advanced verification on mark activation')
  assert.equal((await call('status')).books, 8372)
  let ids = new Set()
  for (let i = 0; i < 8372; i += 60) {
    const page = await call('catalog', { offset: i })
    assert.equal(page.total, 8372)
    for (const it of page.items) ids.add(it.book)
  }
  assert.equal(ids.size, 8372)
  await api.catalog('שבת')
  assert.equal(by('results').querySelectorAll('.item').length, 2)
  await api.toc(1, 'שבת')
  assert.equal(by('results').querySelectorAll('.item').length, 5)
  by('filter').value = 'כה'
  await api.showList()
  assert.equal(by('results').querySelectorAll('.item').length, 2)
  by('results').querySelector('.item').click()
  await wait(() => api.state.current?.focus === 31)
  assert(!calls.some(c => c.method === 'printed'))
  await api.search('פנקס ניסוי יב ג')
  assert.equal(api.state.current?.book, 8, by('read').textContent)
  assert.equal(api.state.current.focus, 0)
  assert(api.state.current.printed)
  assert.equal(api.state.pick.text, 'איתור משלים ראשון')
  await api.search('פנקס ניסוי יב ד')
  assert.equal(api.state.current, null)
  assert.match(by('read').textContent, /יותר מהתאמה/)
  console.log('PASS printed fallback including index zero and refusal of duplicate matches')
  hold = true
  const late = api.search('פנקס ניסוי יב ג')
  await wait(() => calls.filter(c => c.method === 'printed').length >= 3)
  await api.search('עירובין כג')
  await late
  hold = false
  assert.equal(api.state.current.book, 2)
  console.log('PASS late printed result cannot replace a newer search')
  const cases = [
    ['שבת כה', 1, 31],
    ['עירובין כג', 2, 1],
    ['פסחים כד', 3, 1],
    ['יוד כג', 4, 1],
    ['יו״ד כג', 4, 1],
    ['שבת כה:', 1, 41],
    ['שבת כה.', 1, 31],
    ['שבת כה ע״ב', 1, 41],
    ['שבת דף כה', 1, 31],
    ['שבת כג.', 1, 1],
    ['עירובין כד.', 2, 11],
    ['עירובין כד:', 2, 21],
    ['עירובין מד', 2, 31],
    ['שבת כג', 1, 1]
  ]
  for (const [q, b, f] of cases) {
    await api.search(q)
    assert.equal(api.state.current?.book, b, q)
    assert.equal(api.state.current.focus, f, q)
    assert.equal(by('q').value, '')
    assert(!by('read').querySelector('script'))
  }
  console.log('PASS catalogue, selection, 14 sequential queries and sanitization')
  assert.equal(api.state.current.commentary[0].count, 1)
  const els = d.querySelectorAll('.lines .content')
  for (const reverse of [false, true]) {
    const a = els[1].firstChild.firstChild,
      b = els[2].lastChild
    const sel = w.getSelection()
    if (reverse) sel.setBaseAndExtent(b, b.length, a, 0)
    else sel.setBaseAndExtent(a, 0, b, b.length)
    els[reverse ? 1 : 2].parentElement.dispatchEvent(new w.MouseEvent('mouseup'))
    assert.equal(api.state.pick.ref, 'שבת, דף כג. 1 – שבת, דף כג. 2')
    assert.match(by('part').textContent, /בחירה מתוך/)
    assert(by('excerpt').textContent.includes(api.state.pick.ref))
    assert(
      api.state.pick.text.includes('1') && api.state.pick.text.includes('2') && !api.state.pick.text.includes('bad')
    )
    sel.removeAllRanges()
  }
  const pickComment = () => {
    const picker = d.querySelector('.comm-sel')
    picker.value = picker.options[1].value
    return picker.onchange()
  }
  by('dest').value = 'two'
  by('plain').checked = true
  by('plain').onchange()
  await by('insert').onclick()
  assert.equal(edits[0][1], by('excerpt').textContent)
  assert.equal(edits[0][0], 'two')
  assert(edits[0][1].includes('דגמה'))
  await pickComment()
  assert.equal(api.state.pick.ref, 'פירוש ניסוי א')
  els[2].parentElement.dispatchEvent(new w.MouseEvent('mouseup'))
  assert.equal(d.querySelector('.comm').textContent, '')
  await pickComment()
  assert(d.querySelector('.comm').textContent.includes('אין פירוש'))
  assert.equal(api.state.pick.ref, 'שבת, דף כג. 2')
  await by('pin').onclick()
  assert.equal(prefs.pins.length, 1)
  hold = true
  const slow = api.openAt(1, 0)
  await api.openAt(2, 10)
  await slow
  assert.equal(api.state.current.book, 2)
  hold = false
  by('q').value = 'חדש'
  by('q').oninput()
  assert(by('actions').hidden && !api.state.pick)
  await api.fromCursor()
  assert.equal(api.state.current.book, 1)
  await api.navigate('settings')
  await mode('eco')
  await api.navigate('doc')
  const baseline = calls.length
  events.change({ paragraphs: ['a'] })
  await sleep(620)
  assert.equal(calls.length, baseline)
  assert.equal(by('hits').childElementCount, 0)
  await api.search('יוד כג')
  assert.equal(api.state.current?.book, 4)
  await api.navigate('doc')
  by('scan').click()
  await wait(() => by('hits').querySelectorAll('.item').length === 2)
  const ctx = by('hits').querySelectorAll('.surrounding')[1]
  assert.equal(ctx.querySelector('mark').textContent, 'יוד כג')
  assert(ctx.textContent.includes('ביאור · ניסוי'))
  assert(!ctx.querySelector('img'))
  by('docFilter').value = 'לסיום'
  by('docFilter').oninput()
  assert.equal(by('hits').querySelectorAll('.item').length, 1)
  by('docFilter').value = ''
  by('docFilter').oninput()
  console.log('PASS note context, escaping and contextual filter')
  assert.equal(marks.length, 0)
  await mode('advanced')
  await wait(() => marks.length === 2)
  let patched = []
  w.ktavya.marks.patch = async parts => {
    patched.push(parts)
    for (const part of parts) marks = marks.filter(m => m.para !== part.para).concat(part.marks)
  }
  sample[1].text = 'אין הפניה'
  events.change({ paragraphs: ['b'] })
  await wait(() => marks.length === 1)
  assert.equal(calls.filter(c => c.method === 'inspect').at(-1).params.paras.length, 1)
  assert.equal(patched.length, 1)
  assert.equal(patched[0].length, 1)
  assert.equal(patched[0][0].marks.length, 0)
  w.ktavya.marks.patch = async () => {
    throw Error('unsupported')
  }
  sample[1].text = sample[0].text
  events.change({ paragraphs: ['b'] })
  await wait(() => marks.length === 2)
  await mode('balanced')
  await wait(() => marks.length === 2)
  assert.equal(calls.filter(c => c.method === 'scan').at(-1).params.paras.length, 1)
  assert.equal(new Set(marks.map(m => m.para)).size, 2)
  await api.navigate('doc')
  by('scan').click()
  await wait(() => by('scanInfo').textContent.includes('הסתיימה'))
  assert.equal(calls.at(-1).method, 'inspect')
  assert.equal(by('hits').querySelectorAll('.item').length, 2)
  assert.equal(by('hits').querySelectorAll('.surrounding b').length, 1)
  console.log(
    'PASS economy, explicit deep scan, advanced incremental update, empty patch, fallback and separate duplicate origins'
  )
  // A retained first page must not retain obsolete rows behind the More button.
  for (let i = 0; i < 53; i++) sample.push({ key: 'k' + i, text: 'שבת כה' })
  by('scan').click()
  await wait(() => marks.length === 55)
  const firstRow = by('hits').querySelector('.item')
  sample.at(-1).text = 'עירובין כג'
  events.change({ paragraphs: ['k52'] })
  await wait(() => marks.some(m => m.para === 'k52' && m.title.includes('עירובין')))
  assert.equal(by('hits').querySelector('.item'), firstRow)
  assert.match(by('hits').lastElementChild.textContent, /עוד תוצאות/)
  await by('hits').lastElementChild.onclick()
  assert.equal(by('hits').querySelectorAll('.item').length, 55)
  assert(by('hits').lastChild.textContent.includes('עירובין'))
  const oldMark = marks[0]
  let release
  const blocked = new Promise(resolve => {
    release = resolve
  })
  const normal = w.ktavya.helper.call
  let waiting = false
  w.ktavya.helper.call = async (k, p) => {
    const result = await normal(k, p)
    if (k === 'inspect') {
      waiting = true
      await blocked
    }
    return result
  }
  by('scan').click()
  await wait(() => waiting)
  await mode('eco')
  release()
  await sleep(50)
  await events.mark({ id: oldMark.id })
  assert.equal(marks.length, 0)
  assert.equal(by('hits').childElementCount, 0)
  w.ktavya.helper.call = normal
  sample.length = 2
  await mode('balanced')
  await wait(() => marks.length === 2)
  console.log('PASS current pagination, stale full scan discarded, old marks invalidated')
  await api.navigate('settings')
  by('db').value = db + '.missing'
  await by('save').onclick()
  assert.match(by('dbError').textContent, /החיבור הקודם נשמר/)
  assert.equal(prefs.dbPath, db)
  assert.equal((await call('status')).db, db)
  await api.search('פסחים כד:')
  assert(!api.state.current, 'missing amud B must not open A')
  assert.equal(by('q').value, '')
  for (const [query, book] of [
    ['שבת כג.', 1],
    ['עירובין כד.', 2],
    ['יוד כג', 4]
  ]) {
    by('q').value += query
    by('q').dispatchEvent(new w.Event('input'))
    by('find').dispatchEvent(new w.Event('submit', { cancelable: true }))
    await wait(() => api.state.current?.book === book)
    assert.equal(by('q').value, '')
  }
  assert.equal((await call('scan', { paras: [{ key: 'x', text: 'שבת כג. (שם)' }] }))[0].refs.length, 2)
  console.log('PASS form submissions without clearing, missing amud, contextual ibid')
  console.log(
    'PASS bidirectional selection, note routing, focus, pins, race, cursor, refresh, incremental scan, config rollback'
  )
}
const timer = setTimeout(() => {
  console.error('timeout')
  process.exit(2)
}, 30000)
suite()
  .catch(e => {
    console.error(e)
    process.exitCode = 1
  })
  .finally(() => {
    clearTimeout(timer)
    proc.stdin.end()
    w.close()
  })
