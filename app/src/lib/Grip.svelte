<script>
  // The edge between a side panel and the chat: drag it to size the panel,
  // double-click to put it back (Dev Notes #308, DESIGN.md 16.44). The width
  // is kept on this PC. The chat always keeps CHAT_MIN: dragging stops
  // there, and in a smaller window the panels give way first (App.svelte).
  // before: the panel is on this edge's left (else on its right).
  let { before = false, width = $bindable(0), min = 160, save, label } = $props()
  const CHAT_MIN = 360

  let edge
  let dragging = $state(false)
  const panel = () => (before ? edge.previousElementSibling : edge.nextElementSibling)
  const chat = () => (before ? edge.nextElementSibling : edge.previousElementSibling)

  // set: this width, or as near as leaves the chat its room. 0: its own width.
  function set(w) {
    const now = panel().offsetWidth
    const most = Math.max(min, now + chat().offsetWidth - CHAT_MIN)
    width = w ? Math.round(Math.max(min, Math.min(w, most))) : 0
  }
  function keep() {
    try {
      if (width) localStorage.setItem(save, String(width))
      else localStorage.removeItem(save)
    } catch {}
  }

  function down(e) {
    if (e.button) return
    e.preventDefault() // (no text gets selected along the way)
    edge.setPointerCapture(e.pointerId)
    const x0 = e.clientX
    const w0 = panel().offsetWidth
    const move = (ev) => ((dragging = true), set(w0 + (before ? 1 : -1) * (ev.clientX - x0)))
    const up = () => {
      edge.removeEventListener('pointermove', move)
      edge.removeEventListener('pointerup', up)
      edge.removeEventListener('pointercancel', up)
      if (dragging) keep()
      dragging = false
    }
    edge.addEventListener('pointermove', move)
    edge.addEventListener('pointerup', up)
    edge.addEventListener('pointercancel', up)
  }
  function key(e) {
    const step = { ArrowLeft: -10, ArrowRight: 10 }[e.key]
    if (!step) return
    e.preventDefault()
    set(panel().offsetWidth + (before ? step : -step))
    keep()
  }
</script>

<!-- svelte-ignore a11y_no_noninteractive_tabindex, a11y_no_noninteractive_element_interactions -->
<div class="grip" class:before class:dragging bind:this={edge} role="separator" aria-orientation="vertical" aria-label={label} tabindex="0"
  title="Drag to resize; double-click to put it back" onpointerdown={down} ondblclick={() => (set(0), keep())} onkeydown={key}></div>

<style>
  /* Over the panel's own border, taking no room itself. */
  .grip { flex: none; width: 7px; margin: 0 -3px 0 -4px; z-index: 3; cursor: ew-resize; touch-action: none; }
  .grip:hover, .grip.dragging, .grip:focus-visible { background: var(--focus); outline: none; }
</style>
