const { spawn } = require('node:child_process'),
  rl = require('readline'),
  path = require('path'),
  { pathToFileURL } = require('url')
const c = require('@sparticuz/chromium'),
  puppeteer = require('puppeteer-core')
async function bench(browser, dir, mode, patch, distinct, dense) {
  const helper = process.env.HELPER || path.join(__dirname, path.basename(dir))
  const database = process.env.TEST_DB || path.join(__dirname, 'seforim.db')
  const version = require(path.resolve(dir, 'plugin.json')).version
  const engine = spawn(helper, [], { stdio: ['pipe', 'pipe', 'inherit'] })
  let id = 0,
    pending = new Map(),
    page = await browser.newPage()
  try {
    rl.createInterface({ input: engine.stdout }).on('line', l => {
      const r = JSON.parse(l),
        cb = pending.get(r.id)
      pending.delete(r.id)
      if (r.error) console.error(r.error)
      cb(r.result)
    })
    await page.exposeFunction(
      'rpc',
      (method, params) =>
        new Promise(resolve => {
          pending.set(++id, resolve)
          engine.stdin.write(JSON.stringify({ id, method, params }) + '\n')
        })
    )
    page.on('pageerror', console.error)
    await page.evaluateOnNewDocument(
      ({ db, mode, patch }) => {
        window.events = {}
        window.P = []
        window.runs = 0
        window.n = 0
        window.sent = 0
        window.ktavya = {
          on: (k, fn) => (events[k] = fn),
          helper: {
            call: (k, p) => {
              sent += p?.paras?.length || 0
              return rpc(k, p)
            }
          },
          settings: {
            async get(k) {
              return k === 'dbPath' ? db : k === 'scanMode' ? mode : undefined
            },
            async set() {}
          },
          doc: {
            async systems() {
              return []
            },
            async paragraphs() {
              return structuredClone(P)
            },
            async paragraph(key) {
              return P[+key].text
            }
          },
          marks: {
            async set(m) {
              n = structuredClone(m).length
              runs++
            },
            async clear() {}
          },
          ui: { openPane() {}, toast() {} }
        }
        if (patch)
          ktavya.marks.patch = async changes => {
            structuredClone(changes)
            runs++
            return true
          }
      },
      { db: database, mode, patch }
    )
    await page.goto(pathToFileURL(path.resolve(dir, 'index.html')).href)
    await page.waitForFunction(() => runs > 0, { timeout: 5000 })
    const output = await page.evaluate(
      async (dense, distinct) => {
        const base =
          'בפסקה זו מופיע טקסט לדוגמה לצורך בדיקת מהירות ההקלדה בחיבור ארוך. כדי לבדוק את השפעת גודל החיבור נכתוב בכל פסקה כמה משפטים ונוסיף מדי פעם הפניה למקור.'
        const refsList = ['שבת כה', 'עירובין כג', 'שבת כג.', 'פסחים כד', 'יוד כג']
        const median = xs => xs.slice().sort((a, b) => a - b)[Math.floor(xs.length / 2)]
        const measure = async (full, count) => {
          const times = []
          for (let i = 0; i < count; i++) {
            const key = String(P.length - 1)
            if (!full)
              P[+key].text = (distinct ? 'רשומה ' + P.length + ' ' : '') + base + ' שבת כה ' + (i % 2 ? 'א' : 'ב')
            sent = 0
            const before = runs
            const t = performance.now()
            {
              if (full) queueScan(true, true)
              else queueScan(false, false, [key])
              clearTimeout(timer)
              await processScans()
            }
            times.push(+(performance.now() - t).toFixed(2))
            if (runs !== before + 1 || (!full && sent !== 1) || (full && distinct && sent !== P.length))
              throw Error([runs, before, sent, n])
          }
          return { median: median(times), times }
        }
        const records = []
        for (const size of dense ? [5000] : [500, 5000]) {
          P = Array.from({ length: size }, (_, i) => ({
            key: String(i),
            text:
              (distinct ? 'רשומה ' + (i + 1) + ' ' : '') +
              base +
              ((i + 1) % (dense ? 1 : 5) === 0 ? ' ' + refsList[Math.floor(i / (dense ? 1 : 5)) % 5] : '')
          }))
          const full = await measure(true, 3),
            found = n
          const single = await measure(false, 15)
          document.querySelector('[data-tab=doc]').click()
          await new Promise(r => setTimeout(r, 35))
          const list = await measure(false, 9)
          document.querySelector('[data-tab=read]')?.click()
          document.querySelector('#doc').hidden = true
          await new Promise(r => setTimeout(r, 35))
          records.push({
            size,
            words: P.map(x => x.text.split(' ').length).reduce((a, b) => a + b),
            found,
            full,
            single,
            list
          })
        }
        sent = 0
        const before = runs
        for (let i = 0; i < 8; i++) {
          events.change({ paragraphs: [String(P.length - 1)] })
          await new Promise(r => setTimeout(r, 70))
        }
        const during = sent
        await new Promise(r => setTimeout(r, 680))
        return { records, during, after: sent, updates: runs - before }
      },
      dense,
      distinct
    )
    console.log(JSON.stringify({ version, mode, patch, distinct, dense, ...output }))
  } finally {
    engine.stdin.end()
    await page.close()
  }
}
;(async () => {
  const browser = await puppeteer.launch({
    args: c.args,
    executablePath: await c.executablePath(),
    headless: true,
    pipe: true
  })
  try {
    for (const dir of process.argv.slice(2)) {
      const v = require(path.resolve(dir, 'plugin.json')).version
      for (const dense of [false, true]) {
        const list =
          v === '1.6'
            ? [['advanced', false, true]]
            : [
                ['balanced', false, true],
                ['advanced', false, true],
                ['balanced', true, true],
                ['balanced', false, false]
              ]
        for (const opts of list) await bench(browser, dir, ...opts, dense)
      }
    }
  } finally {
    await browser.close()
  }
})().catch(e => {
  console.error(e)
  process.exitCode = 1
})
