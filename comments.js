'use strict'
// Only the chosen row is requested. Render more results on demand.
function commentControls(p, text, picker, notes) {
  let selected = null
  function activate(id) {
    selected = id
    picker.value = id == null ? '' : String(id)
  }
  let release
  function reset() {
    // Removing a long list can clamp scrollTop between two mouse clicks.
    // Retain only empty space until the second click has landed.
    if (state.quickInsert && notes.isConnected && notes.childElementCount) {
      clearTimeout(release)
      const top = document.querySelector('main').scrollTop
      if (top > 0) {
        notes.style.minHeight = notes.offsetHeight + 16 + 'px'
        release = setTimeout(() => {
          notes.style.minHeight = ''
        }, 850)
      }
    }
    activate(null)
    notes.replaceChildren()
  }
  async function load(id, offset = 0) {
    const active = next()
    if (!offset) {
      if (id == null) {
        reset()
        drawPage(p)
        return
      }
      clearTimeout(release)
      notes.style.minHeight = ''
      activate(id)
      const base = p.lines.find(l => l.index === p.focus)
      selectText({
        ref: Logic.space(base.ref),
        text: Logic.withoutNumber(sourceText(text.querySelector('.focus .content')), Logic.space(base.ref)),
        location: bookmark(p)
      })
      notes.replaceChildren(hint('טוען פירושים…'))
    }
    try {
      const page = await helper('comments', { book: p.book, comm: id, focus: p.focus, offset })
      if (!active()) return
      if (!offset) {
        const back = btn('חזרה למקור', () => {
          next()
          reset()
          drawPage(p)
          $('read').querySelector('.focus')?.focus({ preventScroll: true })
        })
        back.id = 'backSource'
        const base = p.lines.find(l => l.index === p.focus)
        notes.replaceChildren(row(back, el('strong', { className: 'grow' }, base?.ref || p.heading || p.title)))
      }
      notes.querySelector('.more')?.remove()
      if (!page.items?.length) {
        notes.append(hint('אין פירוש מקושר לשורה שנבחרה.'))
        notes.scrollIntoView({ block: 'start' })
        return
      }
      const groups = new Map()
      for (const line of page.items) {
        if (!groups.has(line.book)) groups.set(line.book, [])
        groups.get(line.book).push(line)
      }
      let choose = !offset
      for (const lines of groups.values()) {
        const title = lines[0].title
        const list = renderLines(
          lines,
          title,
          (_index, activeList) => {
            notes.querySelectorAll('.lines').forEach(other => {
              if (other !== activeList) other.querySelectorAll('.focus').forEach(n => n.classList.remove('focus'))
            })
          },
          choose ? 0 : -1
        )
        notes.append(el('h2', {}, title), list)
        choose = false
      }
      if (page.more) notes.append(btn('פירושים נוספים', () => load(id, offset + page.items.length), 'more'))
      if (!offset) notes.scrollIntoView({ block: 'start' })
    } catch (e) {
      if (active()) notes.replaceChildren(hint(reason(e), true))
    }
  }
  function option(id, label, title) {
    const o = new Option(label, String(id))
    o.title = title
    picker.append(o)
  }
  picker.append(new Option('מפרשים', ''))
  if (p.commentary.length > 1) option(0, 'כל המפרשים', 'הצגה משותפת לשורה הנבחרת')
  for (const c of p.commentary) option(c.book, c.title.replace(/ על .*$/, ''), c.title + ' · ' + c.count)
  picker.onchange = run(() => load(picker.value === '' ? null : Number(picker.value)))
  return reset
}
