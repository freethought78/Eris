// Settings in windows of their own (DESIGN.md 16.57, 16.65): one for this
// Eris and its user, and one for each server. Each is another window of this
// same page, as a popped-out video is. What's drawn in it is part of the main
// window's app, so it has the same live state, and no connection of its own.
//
// Whatever asks something of "the window" (a question, a key press, the
// clipboard, a file) has to ask the one the person is using: front().
export const SETTINGS = 'eris-settings'
export const serverWindow = (address) => 'eris-server-' + address
const children = new Map() // its name -> the window
let last = window // where the person last clicked or typed

// here: the window something opened by that name is in (this one, where it
// can't have its own).
export const here = (name = SETTINGS) => {
  const w = children.get(name)
  return w && !w.closed ? w : window
}
export const front = () => (last !== window && !last.closed && [...children.values()].includes(last) ? last : window)
export const confirm = (question) => front().confirm(question)

const used = (e) => (last = e.currentTarget)
const watch = (w) => ['pointerdown', 'keydown'].forEach((k) => w.addEventListener(k, used, true))
watch(window)

// The same looks: the app's style sheets, and its colours as they change.
function dress(w) {
  const from = document, to = w.document
  const sheets = () => {
    for (const el of to.head.querySelectorAll('[data-eris]')) el.remove()
    for (const el of from.head.querySelectorAll('link[rel=stylesheet], style')) {
      const c = to.importNode(el, true)
      if (el.href) c.href = el.href // (whole, not relative)
      c.dataset.eris = ''
      to.head.append(c)
    }
  }
  const colours = () => (to.documentElement.style.cssText = from.documentElement.style.cssText)
  sheets()
  colours()
  const seen = [new MutationObserver(sheets), new MutationObserver(colours)]
  seen[0].observe(from.head, { childList: true })
  seen[1].observe(from.documentElement, { attributes: true, attributeFilter: ['style'] })
  return () => seen.forEach((o) => o.disconnect())
}

// openSettingsWindow gives {target, win, close}, or null where a window of
// its own isn't allowed (a browser that blocks it): then it's drawn over Eris.
// onclosed: the person closed it.
export function openSettingsWindow(onclosed, name = SETTINGS, title = 'Settings - Eris') {
  const w = window.open('', name, 'popup,width=980,height=720')
  if (!w) return null
  children.set(name, (last = w))
  w.document.title = title
  const target = w.document.body // (the body itself: the right-click menu is put straight in it)
  target.replaceChildren()
  const undress = dress(w)
  watch(w)
  const gone = () => {
    undress()
    if (children.get(name) === w) children.delete(name)
    if (last === w) last = window
  }
  const closed = () => (gone(), onclosed())
  const leaving = () => w.close() // (a browser: Eris's own tab is closed)
  w.addEventListener('pagehide', closed)
  window.addEventListener('pagehide', leaving)
  return {
    target,
    win: w,
    close() {
      w.removeEventListener('pagehide', closed)
      window.removeEventListener('pagehide', leaving)
      gone()
      if (!w.closed) w.close()
    },
  }
}
