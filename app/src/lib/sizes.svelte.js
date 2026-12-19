// How big each panel's text and pictures are: the rooms, the chat and the
// members, each sized by itself with Shift and the wheel over it (Dev Notes
// #53, DESIGN.md 16.46). Kept on this PC. Scrolling never sizes the whole
// app; Ctrl with + or - does (App.svelte), and Ctrl+0 puts everything back.
const PANELS = ['rooms', 'chat', 'members']
const key = (panel) => `eris-${panel}-scale`
export const sizes = $state(Object.fromEntries(PANELS.map((p) => [p, Number(localStorage.getItem(key(p))) || 1])))

// sizer: the wheel handler for a panel.
export const sizer = (panel) => (e) => {
  if (!e.shiftKey || e.ctrlKey || e.defaultPrevented) return // (a table has its own zoom)
  e.preventDefault()
  const step = (e.deltaY || e.deltaX) < 0 ? 0.1 : -0.1
  sizes[panel] = Math.round(Math.min(2.2, Math.max(0.7, sizes[panel] + step)) * 100) / 100
  try {
    localStorage.setItem(key(panel), String(sizes[panel]))
  } catch {}
}

export function sizesBack() {
  for (const p of PANELS) {
    sizes[p] = 1
    try {
      localStorage.removeItem(key(p))
    } catch {}
  }
}
