// ניקוי ה־HTML של המאגר לפני הצגה: רק תגיות טקסט, בלי מאפיינים (חוץ מסימני המפרשים), בלי סקריפטים
const ALLOWED = new Set([
  'B',
  'STRONG',
  'I',
  'EM',
  'U',
  'BIG',
  'SMALL',
  'SUP',
  'SUB',
  'BR',
  'SPAN',
  'P',
  'H1',
  'H2',
  'H3',
  'H4'
])
// Labels in the text that point to a commentary, by the name the library uses
const COMMENTATORS = {
  'Turei Zahav': 'טורי זהב',
  'Magen Avraham': 'מגן אברהם',
  'Mishnah Berurah': 'משנה ברורה',
  "Be'er HaGolah": 'באר הגולה',
  "Ba'er Hetev": 'באר היטב',
  'Beur HaGra': 'ביאור הגר״א',
  'Pithei Teshuva': 'פתחי תשובה',
  'Siftei Kohen': 'שפתי כהן',
  "Me'irat Einayim": 'מאירת עיניים',
  'Ateret Zekenim': 'עטרת זקנים',
  'Eshel Avraham': 'אשל אברהם'
}
const DROP = new Set(['SCRIPT', 'STYLE', 'IFRAME', 'OBJECT', 'TEMPLATE'])

function cleanHTML(html) {
  const doc = new DOMParser().parseFromString('<body>' + html, 'text/html')
  const out = document.createDocumentFragment()
  const walk = (from, to) => {
    for (const n of from.childNodes) {
      if (n.nodeType === 3) to.append(n.textContent)
      else if (n.nodeType === 1) {
        if (DROP.has(n.tagName)) continue
        // סימן מפרש בתוך השורה (<i data-commentator data-label="א">) – אות קטנה
        if (n.dataset?.commentator !== undefined) {
          if (n.dataset.label) {
            const s = document.createElement('sup')
            s.className = 'lbl'
            s.textContent = n.dataset.label
            s.title = COMMENTATORS[n.dataset.commentator] || 'ציון למפרש'
            to.append(s)
          }
          continue
        }
        if (n.tagName === 'BR') {
          to.append(' ')
          continue
        }
        if (ALLOWED.has(n.tagName)) {
          const e = document.createElement(n.tagName === 'P' ? 'span' : n.tagName)
          walk(n, e)
          to.append(e)
          if (n.tagName === 'P') to.append(' ')
        } else walk(n, to)
      }
    }
  }
  walk(doc.body, out)
  return out
}

/** The words of the source without the commentary labels, which are not part of its text */
const sourceText = node => {
  const copy = document.createElement('div')
  copy.append(node.cloneNode(true))
  copy.querySelectorAll('.lbl').forEach(n => n.remove())
  return copy.textContent.replace(/\s+/g, ' ').trim()
}
const plainText = html => sourceText(cleanHTML(html))
