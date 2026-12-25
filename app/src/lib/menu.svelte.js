// The right-click menu: one at a time, drawn by ContextMenu.svelte (in
// App.svelte). Items are {label, onclick, danger?, disabled?}, a row of
// emoji {emojis, onpick}, or 'sep'.
class Menu {
  at = $state.raw(null) // {x, y, items, win: the window it's in}

  open(e, items) {
    e.preventDefault()
    e.stopPropagation()
    const list = items.filter(Boolean)
    if (list.length) this.at = { x: e.clientX, y: e.clientY, items: list, win: e.view ?? window }
  }

  close() {
    this.at = null
  }
}

export const menu = new Menu()

// The reactions offered first (any emoji can be typed as a reaction too).
export const QUICK_EMOJI = ['👍', '❤️', '😂', '😮', '😢', '🎉', '🔥', '👀']

