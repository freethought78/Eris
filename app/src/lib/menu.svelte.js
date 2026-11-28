// The right-click menu: one at a time, drawn by ContextMenu.svelte (in
// App.svelte). Items are {label, onclick, danger?, disabled?}, a row of
// emoji {emojis, onpick}, or 'sep'.
class Menu {
  at = $state(null) // {x, y, items}

  open(e, items) {
    e.preventDefault()
    e.stopPropagation()
    const list = items.filter(Boolean)
    if (list.length) this.at = { x: e.clientX, y: e.clientY, items: list }
  }

  close() {
    this.at = null
  }
}

export const menu = new Menu()

// The reactions offered first (any emoji can be typed as a reaction too).
export const QUICK_EMOJI = ['👍', '❤️', '😂', '😮', '😢', '🎉', '🔥', '👀']

// ...and the rest on offer (More reactions).
export const MORE_EMOJI = [
  '😀', '😁', '😅', '🤣', '😊', '😍', '😘', '😎', '🤔', '🙄', '😏', '😴', '😬', '😭', '😡', '🤯',
  '🥳', '🤩', '😱', '🥺', '🙏', '👏', '🙌', '💪', '👎', '👌', '✌️', '🤝', '👋', '💯', '✅', '❌',
  '⭐', '💀', '👻', '🤖', '🐐', '🍕', '🍺', '☕', '🎮', '🏆', '🎲', '🃏', '♟️', '🎯', '💔', '🫡',
]
