const L = require('../logic.js')
const assert = require('node:assert/strict')
const rows = [{ ref: 'טקסט א' }, { ref: 'טקסט ב' }]
const expected = { ref: 'טקסט א – טקסט ב', text: 'טקסט בדיקה' }
assert.deepEqual(L.range(rows, 0, 1, 'טקסט בדיקה'), expected)
assert.deepEqual(L.range(rows, 1, 0, 'טקסט בדיקה'), expected)
assert.equal(L.range(rows, 0, 1, '   '), null)
assert.equal(L.plain('שָׁלוֹם־עוֹלָם'), 'שלום־עולם')
assert.equal(L.quote(expected, 'ref', true), '(טקסט א – טקסט ב)')
assert.equal(L.quote({ text: 'שָׁלוֹם' }, 'text', true), 'שלום')
assert.throws(() => L.quote({ text: 'a' }, 'ref', false))
assert(L.variants('שבת כד').includes('שבת כד.'))
assert.deepEqual(L.variants('שבת כה:'), ['שבת כה:'])
assert(L.variants('יוד כג').includes('שו"ע יו"ד סימן כ"ג'))
assert.equal(
  L.near(
    [
      { start: 1, end: 3 },
      { start: 16, end: 19 }
    ],
    15
  ).start,
  16
)
const next = L.generation(),
  prev = next(),
  last = next()
assert.equal(prev(), false)
assert.equal(last(), true)
assert.equal(L.filter([{ key: 'בדיקה ארוכה' }, { key: 'בדיקה אחרת' }], 'ארוכה').length, 1)
const citations = [
  { start: 0, end: 4 },
  { start: 8, end: 12 }
]
assert.equal(L.atCursor(citations, 6, '1234    1234'), null)
assert.equal(L.atCursor(citations, 6, '1234ואז!1234'), null)
assert.equal(L.atCursor(citations, 8, '1234    1234'), citations[1])
assert.equal(L.range([rows[0], { ref: '' }, rows[1]], 0, 2, 'בדיקה').ref, '')
console.log('18 checks passed')
assert.equal(L.withoutNumber('(א) בראשית ברא', 'בראשית, א, א'), 'בראשית ברא')
assert.equal(L.withoutNumber('(ב) בראשית ברא', 'בראשית, א, א'), '(ב) בראשית ברא')
assert.equal(L.withoutNumber('(א) בראשית ברא', ''), '(א) בראשית ברא')
assert.equal(L.withoutNumber('אמר (א) רבי', 'שבת, א'), 'אמר (א) רבי')
const paragraph = 'פתיחה 📚 הַקְדָּמָה שבת כה. סוף'
const at = paragraph.indexOf('שבת')
assert.deepEqual(L.snippet(paragraph, at, at + 6), {
  before: 'פתיחה 📚 הַקְדָּמָה ',
  match: 'שבת כה',
  after: '. סוף'
})
assert.equal(L.snippet('טקסט', 0, 7), null)
const longText = 'לפני '.repeat(50) + 'יוד כג' + ' אחרי'.repeat(50)
const sample = L.snippet(longText, 250, 256)
assert.equal(sample.match, 'יוד כג')
assert(sample.before.startsWith('…') && sample.after.endsWith('…'))
assert(sample.before.length < 60 && sample.after.length < 60)
console.log('PASS bounded UTF-16 context and invalid offsets')
