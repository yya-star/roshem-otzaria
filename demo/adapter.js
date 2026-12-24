// Runs only inside the development preview, never in the installer.
const examples = ['שבת כג.', 'עירובין כד.', 'יוד כג']
const titles = ['שבת', 'עירובין', 'שולחן ערוך, יורה דעה', 'פירוש לדוגמה']
const prefs = {},
  handlers = {}
const draft = document.getElementById('draft')
function inspectSample({ text, key }) {
  const refs = []
  for (const [i, label] of examples.entries()) {
    for (const m of text.matchAll(new RegExp(label.replace('.', '[.]'), 'g')))
      refs.push({ label, ref: label, start: m.index, end: m.index + label.length, book: i + 1, line: 1 })
  }
  refs.sort((a, b) => a.start - b.start)
  return { key, refs }
}
function exampleBook(book, focus = 1) {
  const title = titles[book - 1]
  return {
    book,
    title,
    focus,
    heading: 'דוגמה',
    lines: [
      {
        index: 1,
        ref: examples[book - 1] || title,
        html:
          book === 4 ? 'פירוש מלאכותי לבדיקת הממשק בלבד.' : 'שורת המחשה לבדיקת בחירה, שמירה והעתקה. אין כאן ציטוט מספר.'
      },
      {
        index: 2,
        ref: (examples[book - 1] || title) + ' · מקטע 2',
        html: 'מקטע שני להדגמה. אפשר לבחור אותו בנפרד ולשלוח אותו ישירות לטיוטה.'
      },
      {
        index: 3,
        ref: (examples[book - 1] || title) + ' · מקטע 3',
        html: 'מקטע שלישי להדגמה. אפשר לשנות את היעד לביאור ולנסות שוב.'
      },
      ...[
        'החלונית מציגה את מראה המקום בראש הקטע. אפשר לבחור קטע אחד או לסמן רצף מילים מכמה קטעים סמוכים.',
        'את גודל האותיות אפשר לשנות בעזרת הכפתורים שבשורת הלשוניות.',
        'מראה המקום נשאר גלוי בתחתית החלונית. לחיצה עליו מציגה את הנוסח שיישלח לטיוטה.',
        'לחיצה על הכוכב שומרת את המיקום בלשונית שמורים. אפשר לחזור אליו גם אחרי חיפוש אחר.',
        'בלשונית בחיבור תמצאו את כל ההפניות המוכרות שבטיוטה. לצד כל הפניה מוצגות מילים מההקשר שלה.',
        'נסו לבחור את האפשרות מראה מקום בלבד ולהוסיף אותה בסוף הטיוטה.'
      ].map((html, i) => ({ index: i + 4, ref: (examples[book - 1] || title) + ' · מקטע ' + (i + 4), html }))
    ],
    commentary: book === 4 ? [] : [{ book: 4, title: titles[3], count: 1 }]
  }
}
async function demoCall(action, q) {
  switch (action) {
    case 'config':
      return true
    case 'status':
      return { db: 'הדגמת ממשק', books: 4, manual: false, indexed: true, contents: true, links: true }
    case 'printed':
      return {}
    case 'scan':
    case 'inspect':
      return q.paras.map(inspectSample)
    case 'catalog': {
      const items = titles.map((title, i) => ({ title, book: i + 1 })).filter(item => item.title.includes(q.query))
      return { items, total: items.length }
    }
    case 'toc':
      return { items: [{ title: 'דוגמה', book: q.book, line: 1 }], total: 1 }
    case 'open':
      return exampleBook(q.book, q.line || 1)
    case 'comments':
      return { items: [{ ...exampleBook(4).lines[0], book: 4, title: titles[3] }] }
    case 'restore':
      return { book: titles.indexOf(q.title) + 1, line: Number(q.ref.match(/מקטע (\d+)$/)?.[1] || 1) }
    case 'pick':
      throw Error('בחירת מאגר זמינה בתוסף המותקן.')
  }
}
function insertSample(text) {
  draft.setRangeText(' ' + text, draft.selectionEnd, draft.selectionEnd, 'end')
  handlers.change({ all: true })
}
window.ktavya = {
  settings: {
    async get(k) {
      return prefs[k]
    },
    async set(k, v) {
      prefs[k] = v
    }
  },
  helper: { call: demoCall },
  marks: { async set() {}, async clear() {} },
  on: (k, f) => (handlers[k] = f),
  ui: { openPane() {} },
  doc: {
    async selectedText() {
      return draft.value.slice(draft.selectionStart, draft.selectionEnd)
    },
    async systems() {
      return [{ id: 'demo', name: 'דוגמה' }]
    },
    async paragraphs() {
      return [{ key: 'p', text: draft.value }]
    },
    async paragraph() {
      return draft.value
    },
    async cursor() {
      return { para: 'p', offset: draft.selectionEnd }
    },
    async goto(key, at) {
      draft.focus()
      draft.setSelectionRange(at, at)
    }
  },
  edit: {
    async insertAfterSelection(s) {
      insertSample(s)
    },
    async insertText(s) {
      insertSample(s)
    },
    async insertNote(id, s) {
      insertSample('[' + s + ']')
    }
  }
}
draft.setSelectionRange(draft.value.length, draft.value.length)
draft.oninput = () => handlers.change?.({ all: true })
for (const example of examples) {
  const button = document.createElement('button')
  button.textContent = example
  button.onclick = () => search(example)
  document.getElementById('choices').append(button, ' ')
}

document.getElementById('resetDraft').onclick = () => {
  draft.value = draft.defaultValue
  draft.setSelectionRange(draft.value.length, draft.value.length)
  handlers.change?.({ all: true })
}
