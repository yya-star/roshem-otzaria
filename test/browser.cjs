// Real Chromium + compiled Go helper. The editor's transport and preferences are local test doubles.
const assert = require('node:assert/strict')
const path = require('node:path'),
  { pathToFileURL } = require('node:url')
const cp = require('node:child_process'),
  readline = require('node:readline')
const chromium = process.env.CHROMIUM_PATH
    ? { executablePath: async () => process.env.CHROMIUM_PATH, args: ['--no-sandbox', '--disable-dev-shm-usage'] }
    : require('@sparticuz/chromium'),
  puppeteer = require('puppeteer-core')
const root = path.resolve(__dirname, '..')
const engine = cp.spawn(path.resolve(process.argv[2]), [], { stdio: ['pipe', 'pipe', 'inherit'] })
const db = path.resolve(process.argv[3])
let id = 0
const pending = new Map()
readline.createInterface({ input: engine.stdout }).on('line', line => {
  const reply = JSON.parse(line),
    call = pending.get(reply.id)
  pending.delete(reply.id)
  if (reply.error) call.reject(Error(reply.error))
  else call.resolve(reply.result)
})
function call(method, params = {}) {
  return new Promise((resolve, reject) => {
    pending.set(++id, { resolve, reject })
    engine.stdin.write(JSON.stringify({ id, method, params }) + '\n')
  })
}
let browser
async function main() {
  browser = await puppeteer.launch({
    executablePath: await chromium.executablePath(),
    args: chromium.args,
    pipe: !process.env.CHROMIUM_PATH,
    headless: true
  })
  const page = await browser.newPage()
  const errors = []
  page.on('pageerror', e => errors.push(e.message))
  page.setDefaultTimeout(5000)
  await page.exposeFunction('rpc', call)
  await page.evaluateOnNewDocument(db => {
    const prefs = {
        dbPath: db + (location.search.includes('offline') ? '_missing' : ''),
        live: !location.search.includes('legacy'),
        scanMode: location.search.includes('advanced') ? 'advanced' : undefined
      },
      events = {}
    window.mock = { prefs, events, marks: [], selection: '', edits: [] }
    window.ktavya = {
      on: (k, f) => (events[k] = f),
      helper: { call: window.rpc },
      ui: { openPane() {} },
      settings: {
        async get(k) {
          return prefs[k]
        },
        async set(k, v) {
          prefs[k] = v
        }
      },
      marks: {
        async set(m) {
          mock.marks = m
        },
        async clear() {
          mock.marks = []
        }
      },
      doc: {
        async paragraphs() {
          return [{ key: 'p', text: 'שבת כג. וכן בדף כד. עיין שם. פסחים כד:' }]
        },
        async cursor() {
          return { para: 'p', offset: 1 }
        },
        async paragraph() {
          return 'שבת כה'
        },
        async goto() {},
        async systems() {
          return [{ id: 'n', name: 'ציונים' }]
        },
        async selectedText() {
          return mock.selection
        }
      },
      edit: {
        async insertText(t) {
          mock.edits.push(t)
        },
        async insertNote(id, t) {
          mock.edits.push([id, t])
        },
        async insertAfterSelection(t) {
          mock.edits.push('after ' + t)
        }
      }
    }
  }, db)
  await page.setViewport({ width: 346, height: 690 })
  await page.goto(pathToFileURL(path.join(root, 'index.html')).href)
  await page.waitForFunction(() => mock.marks.length > 0)
  assert.equal(await page.$eval('#mode', n => n.value), 'balanced')
  await page.click('#opts')
  await page.select('#mode', 'eco')
  await page.waitForFunction(() => mock.marks.length === 0 && mock.prefs.scanMode === 'eco')
  await page.click('[data-tab=doc]')
  await page.click('#scan')
  await page.waitForFunction(() => document.querySelectorAll('#hits .item').length === 4)
  assert.equal(await page.evaluate(() => mock.marks.length), 0)
  await page.click('#opts')
  await page.select('#mode', 'advanced')
  await page.waitForFunction(() => mock.marks.length === 4)
  assert.deepEqual(await page.evaluate(() => mock.marks.map(x => x.style)), ['dotted', 'dotted', 'dotted', 'dashed'])
  await page.click('[data-tab=doc]')
  assert.equal(await page.$$eval('#hits .surrounding mark', xs => xs.length), 4)
  assert.equal(await page.$eval('#hits mark', el => el.textContent), 'שבת כג.')
  await page.click('#review')
  assert.equal(await page.$$eval('#hits .item', xs => xs.length), 1)
  await page.click('#hits .item')
  assert(await page.$eval('#actions', n => n.hidden))
  async function query(q, expected) {
    await page.focus('#q')
    await page.keyboard.type(q)
    await page.keyboard.press('Enter')
    await page.waitForFunction(
      ref => document.querySelector('#citation').textContent === ref && !document.querySelector('#actions').hidden,
      {},
      expected
    )
    assert.equal(await page.$eval('#q', n => n.value), '')
  }
  await query('פנקס ניסוי יב ג', 'פנקס ניסוי, פרק י״ב, סעיף ג')
  await page.waitForSelector('.notice', { visible: true })
  assert.match(await page.$eval('.notice', n => n.textContent), /הרשום בספר/)
  for (const [q, ref] of [
    ['שבת כה', 'שבת, דף כה. 1'],
    ['עירובין כג', 'עירובין, דף כג. 1'],
    ['יוד כג', 'שולחן ערוך, יורה דעה, סימן כג 1'],
    ['פסחים כד', 'פסחים, דף כד. 1'],
    ['שבת כה:', 'שבת, דף כה: 1'],
    ['שבת כג.', 'שבת, דף כג. 1']
  ])
    await query(q, ref)
  await page.waitForSelector('.notice', { visible: true })
  await query('עירובין כד.', 'עירובין, דף כד. 1')
  await query('עירובין כד:', 'עירובין, דף כד: 1')
  await query('שבת כג.', 'שבת, דף כג. 1')
  await page.click('#reading')
  assert(await page.$eval('header', n => n.hidden))
  assert(await page.$eval('#actions', n => !n.hidden))
  await page.click('.bar button:nth-child(3)')
  await page.waitForFunction(
    () => document.querySelector('#citation').textContent === 'שבת, דף כג: 1' && document.querySelector('header').hidden
  )
  await page.click('.bar button:first-child')
  await page.waitForFunction(
    () => document.querySelector('#citation').textContent === 'שבת, דף כג. 1' && document.querySelector('header').hidden
  )
  await page.click('#where')
  assert(await page.$eval('#choice', n => !n.hidden && n.classList.contains('destFirst')))
  await page.click('[data-for=dest] button:nth-child(2)')
  assert.equal(await page.$eval('#whereText', n => n.textContent), 'ציונים')
  await page.click('#where')
  await page.click('[data-for=dest] button:first-child')
  await page.keyboard.press('Escape')
  assert.equal(await page.$eval('header', n => n.hidden), false)
  console.log('PASS reading mode, next, previous, changing destination, Escape')
  await page.click('#reviewQuote')
  assert.equal(await page.$eval('#excerpt', n => n.hidden), false)
  assert.equal(await page.$eval('#excerpt', n => n.textContent), await page.$eval('#insert', n => n.title))
  await page.click('.startSearch')
  await page.waitForSelector('.resume')
  await page.click('.resume')
  await page.waitForFunction(() => document.querySelector('#citation').textContent === 'שבת, דף כג. 1')
  // Labels that point to a commentary are shown, but they are not words of the source.
  assert.deepEqual(
    await page.evaluate(() => {
      const html =
        '<i data-commentator="Ateret Zekenim" data-label="♦"></i><i data-commentator="Magen Avraham" data-label="א"></i>אפילו <i data-commentator="X" data-label="ב"></i>לכבד<br>את'
      const shown = cleanHTML(html)
      return [plainText(html), ...[...shown.querySelectorAll('.lbl')].map(n => n.title)]
    }),
    ['אפילו לכבד את', 'עטרת זקנים', 'מגן אברהם', 'ציון למפרש']
  )
  // The title opens the contents at the heading being read.
  await page.click('.bar .title')
  await page.waitForSelector('#results .item.here')
  assert.equal(await page.$$eval('#results .item.here', xs => xs.length), 1)
  await page.click('#results .item.here')
  await page.waitForFunction(() => document.querySelector('#citation').textContent === 'שבת, דף כג. 1')
  // Vowels are shown and hidden without the save button.
  const pointed = () => page.$eval('#read .focus .content', n => /[\u05B0-\u05BC]/.test(n.textContent))
  assert.equal(await pointed(), true)
  for (const shown of [false, true]) {
    await page.click('#opts')
    await page.click('#vowels')
    await page.waitForFunction(v => mock.prefs.vowels === v, {}, shown)
    await page.click('[data-tab=read]')
    assert.equal(await pointed(), shown)
  }
  // A commentary named before the place is opened with it.
  await page.focus('#q')
  await page.keyboard.type((await page.$eval('.comm-sel option:nth-child(3)', n => n.text)) + ' שבת כג')
  await page.keyboard.press('Enter')
  await page.waitForSelector('.comm .focus')
  assert.equal(await page.$$eval('.comm h2', xs => xs.length), 1)
  assert.match(await page.$eval('.bar strong', n => n.textContent), /^שבת/)
  await page.select('.comm-sel', '0')
  await page.waitForSelector('.comm .focus')
  assert.equal(await page.$$eval('.comm h2', xs => xs.length), 2)
  await page.select('.comm-sel', await page.$eval('.comm-sel option:nth-child(3)', n => n.value))
  await page.waitForFunction(() => document.querySelectorAll('.comm h2').length === 1)
  await page.waitForSelector('.comm .focus')
  await page.click('#backSource')
  await page.waitForFunction(() => document.querySelector('#citation').textContent === 'שבת, דף כג. 1')
  assert.equal(await page.$('.comm .focus'), null)
  await page.select('.comm-sel', '5')
  await page.waitForSelector('.comm .focus')
  await page.click('#pin')
  await page.waitForSelector('#toast', { visible: true })
  assert(
    await page.evaluate(
      () =>
        document.querySelector('#toast').getBoundingClientRect().bottom <= document.querySelector('#actions').offsetTop
    ),
    'a message covers the reference'
  )
  await page.waitForFunction(() => mock.prefs.pins?.[0]?.book === 5)
  await page.evaluate(() => {
    mock.prefs.pins[0].book = 9999
    mock.prefs.pins[0].line = 456
  })
  await page.click('[data-tab=pins]')
  await page.click('#saved .item')
  await page.waitForFunction(() => document.querySelector('.bar strong')?.textContent.startsWith('פירוש ניסוי'))
  await page.evaluate(() => (mock.selection = 'פסחים כד'))
  await page.click('#here')
  await page.waitForFunction(() => document.querySelector('.bar strong')?.textContent.startsWith('פסחים'))
  await page.click('#insert')
  await page.waitForFunction(() => mock.edits[0]?.startsWith('after '))
  await page.click('.lines article:first-child')
  assert.equal(await page.$eval('#format', n => n.value), 'text')
  assert.equal(await page.$eval('#format option[value=ref]', n => n.disabled), true)
  for (const width of [260, 290, 346, 400, 460, 650]) {
    await page.setViewport({ width, height: 660 })
    assert(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth), 'overflow at ' + width)
    // The controls stay one line each, so most of the pane is left for the text.
    const chrome = await page.evaluate(() =>
      ['header', '.bar', 'footer'].reduce((sum, s) => sum + document.querySelector(s).offsetHeight, 0)
    )
    assert(chrome <= 160, 'controls take ' + chrome + 'px at ' + width)
  }

  // Exercise real mouse events. Clicking a word twice should insert the whole segment only when enabled.
  await page.evaluate(() => {
    mock.edits = []
    mock.selection = ''
  })
  await query('שבת כג.', 'שבת, דף כג. 1')
  const first = '#read > .lines article:nth-child(2) .content strong'
  const second = '#read > .lines article:nth-child(3) .content strong'
  const double = async selector => page.click(selector, { count: 2 })
  const edits = () => page.evaluate(() => mock.edits)
  const toggle = async enabled => {
    await page.click('#opts')
    await page.click('#quickInsert')
    await page.waitForFunction(
      flag => mock.prefs.quickInsert === flag && !document.querySelector('#quickInsert').disabled,
      {},
      enabled
    )
    await page.click('[data-tab=read]')
  }
  await double(first)
  assert.deepEqual(await edits(), [])
  assert.equal(await page.$eval('#quickInsert', n => n.checked), false)
  await toggle(true)
  await page.click(second)
  assert.deepEqual(await edits(), [])
  await page.click('#plain')
  await page.evaluate(() => {
    navigator.clipboard.writeText = async t => (mock.copied = t)
  })
  await page.click('#how')
  await page.click('#choice [data-for=format] button:nth-child(2)')
  assert(await page.$eval('#choice', n => n.hidden))
  await page.click('#reviewQuote')
  assert.equal(await page.$eval('#excerpt', n => n.textContent), 'דגמה 2')
  await page.click('#copy')
  assert.equal(await page.evaluate(() => mock.copied), 'דגמה 2')
  // Ctrl+C on marked words obeys the same checkbox.
  const marked = await page.evaluate(selector => {
    window.getSelection().selectAllChildren(document.querySelector(selector))
    const event = new ClipboardEvent('copy', { bubbles: true, cancelable: true, clipboardData: new DataTransfer() })
    document.querySelector(selector).dispatchEvent(event)
    window.getSelection().removeAllRanges()
    return event.clipboardData.getData('text/plain')
  }, second)
  assert.match(marked, /^[^\u05b0-\u05bc]*דגמה/)
  await page.select('#format', 'both')
  await double(first)
  await page.waitForFunction(() => mock.edits.length === 1)
  assert.deepEqual(await edits(), ['after ״דגמה 1״ (שבת, דף כג. 1)'])
  await page.select('#dest', 'n')
  await page.select('#format', 'ref')
  await double(second)
  await page.waitForFunction(() => mock.edits.length === 2)
  assert.deepEqual((await edits())[1], ['n', '(שבת, דף כג. 2)'])
  await double('#read > .lines article:first-child')
  assert.equal((await edits()).length, 2)
  await page.click(first)
  await page.select('#format', 'text')
  await page.select('.comm-sel', '0')
  await page.waitForSelector('.comm .lines article')
  await double('.comm .lines article .content')
  await page.waitForFunction(() => mock.edits.length === 3)
  assert.deepEqual((await edits())[2], ['n', 'טקסט פירוש לדוגמה'])
  await page.evaluate(() => {
    ktavya.doc.systems = async () => []
  })
  await double(first)
  await page.waitForFunction(() => document.querySelector('#toast').textContent.includes('מערכת הביאורים השתנתה'))
  await double(second)
  assert.equal((await edits()).length, 3)
  await page.select('#dest', '')
  await toggle(false)
  await double(first)
  assert.equal((await edits()).length, 3)
  console.log(
    'PASS optional double-click, whole segment, one edit, note routing, reference only, unpointed text, commentary, headings and vanished note destination'
  )
  await page.goto(pathToFileURL(path.join(root, 'index.html')).href + '?offline=1')
  await page.waitForFunction(() => mock.marks.length === 4 && mock.marks.every(x => x.style === 'dashed'))
  await page.click('[data-tab=doc]')
  assert.equal(await page.$$eval('#hits .item.pending', xs => xs.length), 4)
  await page.click('#hits .item')
  assert(await page.$eval('#actions', n => n.hidden))
  await page.focus('#q')
  await page.keyboard.type('עירובין כד.')
  await page.keyboard.press('Enter')
  await page.waitForFunction(() => document.querySelector('#read').textContent.includes('זוהתה הפניה'))
  await page.click('#opts')
  await page.$eval(
    '#db',
    (n, path) => {
      n.value = '"' + path + '"'
      n.focus()
    },
    path.dirname(path.dirname(db))
  )
  await page.keyboard.press('Enter')
  await page.waitForFunction(() => document.querySelector('#citation').textContent === 'עירובין, דף כד. 1')
  console.log('PASS sequential searches, resume, preview, commentary return and automatic lookup after connecting')
  const url = pathToFileURL(path.join(root, 'index.html')).href
  for (const [suffix, mode] of [
    ['legacy', 'eco'],
    ['advanced', 'advanced']
  ]) {
    await page.goto(url + '?' + suffix)
    await page.waitForSelector('#badge.ok')
    assert.equal(await page.$eval('#mode', n => n.value), mode)
  }
  console.log('PASS settings UI, manual scan without marks, legacy opt-out and saved mode')
  assert.deepEqual(errors, [])
  console.log(
    'PASS',
    await browser.version(),
    'manual search, context, review, comments, restored bookmark after ID change, selection, citation guard, six widths, offline mode'
  )
}
main()
  .catch(async e => {
    console.error(e)
    if (browser) {
      const page = (await browser.pages()).at(-1)
      console.error(await page.evaluate(() => document.body.innerText.slice(0, 650)))
    }
    process.exitCode = 1
  })
  .finally(async () => {
    engine.stdin.end()
    await browser?.close()
  })
