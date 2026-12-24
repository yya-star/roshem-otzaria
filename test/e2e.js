// בדיקה מקצה לקצה: כתביא בכרום, קבצי התוסף, ה־helper האמיתי והמאגר של אוצריא שבמחשב.
// במקום המפעיל – Node מעביר את /api/plugins/list ו־/api/plugins/call (כמו windows-exe-go/plugins.go).
// הרצה: node e2e.js <KtavYad.html>   (CHROME – נתיב לכרום; דרוש helper.exe בתיקיית התוסף ומאגר של אוצריא)
const fs = require('fs')
const path = require('path')
const { spawn } = require('child_process')
const puppeteer = require('puppeteer-core')
const { pathToFileURL } = require('node:url')

const html = path.resolve(process.argv[2] || path.join(__dirname, '../../../source/KtavYad.html'))
const root = path.join(__dirname, '..')
const CHROME = process.env.CHROME || 'C:\\Program Files\\Google\\Chrome\\Application\\chrome.exe'

function pluginFiles() {
  const files = {}
  const walk = dir => {
    for (const f of fs.readdirSync(dir, { withFileTypes: true })) {
      const p = path.join(dir, f.name)
      const rel = path.relative(root, p).split(path.sep).join('/')
      if (f.isDirectory()) {
        if (!['helper', 'test', 'installer', 'dist', 'node_modules', '.git'].includes(f.name)) walk(p)
      } else if (/\.(html?|js|css|json|svg|txt|md)$/i.test(f.name)) files[rel] = fs.readFileSync(p, 'utf8')
    }
  }
  walk(root)
  return files
}

// ה־helper: שורת JSON לכל בקשה
const proc = spawn(path.join(root, 'helper.exe'), [], { stdio: ['pipe', 'pipe', 'inherit'] })
const waiting = new Map()
let next = 0,
  buf = ''
proc.stdout.setEncoding('utf8')
proc.stdout.on('data', d => {
  buf += d.toString('utf8')
  let i
  while ((i = buf.indexOf('\n')) >= 0) {
    const line = buf.slice(0, i)
    buf = buf.slice(i + 1)
    const r = JSON.parse(line)
    waiting.get(r.id)?.(r.error ? { error: r.error } : { result: r.result })
    waiting.delete(r.id)
  }
})
const call = (method, params) =>
  new Promise(res => {
    const id = ++next
    waiting.set(id, res)
    proc.stdin.write(JSON.stringify({ id, method, params }) + '\n')
  })

const TEXT =
  'כמבואר בשו״ע או״ח סי׳ רמב סעיף א, ובמשנה ברורה סימן רמב ס״ק ג. ועיין ברכות ב. ובבראשית א, א. ובשו"ע רמב א (לא ברור באיזה חלק).'

;(async () => {
  const browser = await puppeteer.launch({
    executablePath: CHROME,
    args: ['--allow-file-access-from-files'],
    headless: true
  })
  const page = await browser.newPage()
  page.on('pageerror', e => console.error('pageerror', e.message))
  await page.exposeFunction('kyPluginCall', (method, params) => call(method, params))
  await page.exposeFunction('kyPluginList', () => ({
    plugins: [{ id: 'otzaria', helper: true, files: pluginFiles() }]
  }))
  await page.goto(pathToFileURL(html).href)
  // העורך מוכן כשיש חיבור פתוח; במחשב עמוס זה לוקח יותר מזמן קבוע
  await page.waitForFunction(async () => {
    const { app } = await import('ky/src/ctx.js')
    return !!app.view && !!app.meta
  })
  await new Promise(r => setTimeout(r, 1000))
  const out = await page.evaluate(async TEXT => {
    const wait = ms => new Promise(r => setTimeout(r, ms))
    const until = async (f, ms = 20000) => {
      for (let t = 0; t < ms; t += 100) {
        const v = await f()
        if (v) return v
        await wait(100)
      }
      return null
    }
    const { app } = await import('ky/src/ctx.js')
    const { disk } = await import('ky/src/io/disk.js')
    const { syncFolderPlugins } = await import('ky/src/plugins/folder.js')
    const { startBackgroundPlugins } = await import('ky/src/plugins/host.js')
    const { runCommand } = await import('ky/src/commands.js')
    const real = window.fetch
    window.fetch = async (url, init) => {
      if (url === '/api/plugins/list') return new Response(JSON.stringify(await window.kyPluginList()))
      if (url === '/api/plugins/call') {
        const q = JSON.parse(init.body)
        return new Response(JSON.stringify(await window.kyPluginCall(q.method, q.params)))
      }
      return real(url, init)
    }
    disk.on = true
    const v = app.view
    v.dispatch(v.state.tr.insertText(TEXT, 1))
    await syncFolderPlugins(async () => true)
    startBackgroundPlugins()
    const o = {}
    o.marks = await until(() => {
      const m = [...document.querySelectorAll('.plg-mark[data-plugin="otzaria"]')].map(x => x.textContent)
      return m.length >= 4 && m
    })
    o.titles = [...document.querySelectorAll('.plg-mark[data-plugin="otzaria"]')].map(x => x.title)
    // לחיצה על הסימון הראשון – נפתחת החלונית עם לשון המקור
    const mark = document.querySelector('.plg-mark[data-plugin="otzaria"]')
    const r = mark.getBoundingClientRect()
    const pos = v.posAtCoords({ left: r.left + 2, top: r.top + r.height / 2 })
    v.someProp('handleClick', f => f(v, pos.pos, new MouseEvent('click')))
    const frame = document.querySelector('.plugin-frame')
    o.tab = await until(() => document.querySelector('.ol-tab.active')?.textContent)
    // הדף מבודד: בודקים את מה שהוא הכניס לחיבור דרך הכפתורים
    o.frame = !!frame
    o.passageShown = await until(() => app.prefs.outlineTab === 'plugin:otzaria')
    return o
  }, TEXT)
  // התוכן שבתוך הדף המבודד – דרך ה־frame של puppeteer
  const f = await (await page.waitForSelector('.plugin-frame')).contentFrame()
  out.passage = await f.evaluate(async () => {
    for (let i = 0; i < 100 && !document.querySelector('.bar strong'); i++) await new Promise(r => setTimeout(r, 100))
    return {
      title: document.querySelector('.bar strong')?.textContent,
      focus: document.querySelector('.lines article.focus')?.textContent.slice(0, 40),
      commentaries: [...document.querySelectorAll('.comm-sel option')].slice(1, 6).map(o => o.textContent)
    }
  })
  // מפרש: משנה ברורה
  out.comm = await f.evaluate(async () => {
    const picker = document.querySelector('.comm-sel')
    const o = [...picker.options].find(x => x.textContent.startsWith('משנה ברורה'))
    if (o) {
      picker.value = o.value
      picker.dispatchEvent(new Event('change'))
    }
    for (let i = 0; i < 100 && !document.querySelector('.comm h2'); i++) await new Promise(r => setTimeout(r, 100))
    return {
      title: document.querySelector('.comm h2')?.textContent,
      first: document.querySelector('.comm article')?.textContent.slice(0, 30)
    }
  })
  // הכנסת מראה מקום לחיבור
  await f.evaluate(() => {
    document.querySelector('.lines article.focus').dispatchEvent(new MouseEvent('mouseup'))
    document.getElementById('format').value = 'ref'
    document.getElementById('insert').click()
  })
  await new Promise(r => setTimeout(r, 800))
  out.inserted = await page.evaluate(async () => {
    const { app } = await import('ky/src/ctx.js')
    return app.view.state.doc.textContent.match(/\(שולחן ערוך[^)]*\)/)?.[0] || null
  })
  // הפקודה "פתיחת המקור שליד הסמן": הסמן בתוך "משנה ברורה סימן רמב"
  await page.evaluate(async () => {
    const { app } = await import('ky/src/ctx.js')
    const { TextSelection } = await import('prosemirror-state')
    const { runCommand } = await import('ky/src/commands.js')
    const v = app.view
    let at = 0
    v.state.doc.descendants((n, pos) => {
      if (!at && n.isText && n.text.includes('משנה ברורה')) at = pos + n.text.indexOf('משנה ברורה') + 3
    })
    v.dispatch(v.state.tr.setSelection(TextSelection.create(v.state.doc, at)))
    runCommand('plg.otzaria.open-here')
  })
  out.openHere = await f.evaluate(async () => {
    for (let i = 0; i < 100 && !document.querySelector('.bar strong')?.textContent.startsWith('משנה ברורה'); i++)
      await new Promise(r => setTimeout(r, 100))
    return document.querySelector('.bar strong')?.textContent
  })
  console.log(JSON.stringify(out, null, 1))
  const ok = out.marks?.length === 4 && out.passage.title?.startsWith('שולחן ערוך') && out.comm.title && out.inserted
  await browser.close()
  proc.stdin.end()
  process.exit(ok ? 0 : 1)
})().catch(e => {
  console.error(e)
  process.exit(1)
})
