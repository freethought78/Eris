// What the app has to say (Dev Notes #188), in two ways only:
//
// - say(): passing news, a small line in the corner that barely draws the
//   eye and goes by itself after a few seconds (click it to go sooner).
// - post(): anything you need time to answer, or would want to come back
//   to (a controller offered to you, a missed call, a driver to install),
//   goes to "Eris", a conversation of the app's own at the top of your
//   direct messages. It stays until you remove it; its buttons work until
//   what they answer is over. Kept on this PC (the buttons aren't: after a
//   restart an old offer shows without them).
const KEY = 'eris-inbox'
const KEEP = 50

function load() {
  try {
    const list = JSON.parse(localStorage.getItem(KEY) || '[]')
    return Array.isArray(list) ? list.map((n) => ({ ...n, actions: [] })) : []
  } catch {
    return []
  }
}

let seq = 0

class Notes {
  toasts = $state([]) // {id, text, bad}
  inbox = $state(load()) // {id, key, at, text, link, actions: [{label, primary}], outcome}
  unread = $state(0)
  open = $state(false) // the Eris conversation is shown
  #runs = new Map() // note id -> [functions], by action index

  // say: passing news. bad: something went wrong (shown a little longer).
  say(text, { bad = false, ms = 0 } = {}) {
    text = String(text || '').trim()
    if (!text) return
    if (this.toasts.some((t) => t.text === text)) return
    const id = ++seq
    this.toasts = [...this.toasts.slice(-2), { id, text, bad }]
    setTimeout(() => this.drop(id), ms || (bad ? 8000 : 4500))
  }

  drop(id) {
    this.toasts = this.toasts.filter((t) => t.id !== id)
  }

  // post: into the Eris conversation. key: a later post with the same key
  // replaces the earlier one. actions: [{label, primary, run}]; one being
  // pressed ends them all (run's answer, if any, is written under it).
  post(text, { key = '', link = '', actions = [], quiet = false } = {}) {
    const id = `${Date.now()}-${++seq}`
    const old = key ? this.inbox.find((n) => n.key === key) : null
    if (old) this.#runs.delete(old.id)
    // asked: it had buttons (after a restart, they're gone: it says so).
    const note = { id, key, at: Date.now(), text, link, actions: actions.map(({ label, primary }) => ({ label, primary: !!primary })), asked: actions.length > 0, outcome: '' }
    this.inbox = [note, ...this.inbox.filter((n) => n !== old)].slice(0, KEEP)
    if (actions.length) this.#runs.set(id, actions.map((a) => a.run))
    if (!this.open) this.unread++
    this.#save()
    if (!quiet) this.say(`${firstLine(text)} · see @Eris`)
    return id
  }

  async act(id, i) {
    const runs = this.#runs.get(id)
    const note = this.inbox.find((n) => n.id === id)
    if (!runs || !note) return
    this.#runs.delete(id)
    const label = note.actions[i]?.label || ''
    note.actions = []
    note.outcome = label
    try {
      const said = await runs[i]?.()
      if (typeof said === 'string' && said) note.outcome = said
    } catch (e) {
      note.outcome = `${label}: ${e?.message || e}`
    }
    this.#save()
  }

  // over: what a note answers is over (an offer withdrawn, say).
  over(key, outcome) {
    const note = this.inbox.find((n) => n.key === key && n.actions.length)
    if (!note) return
    this.#runs.delete(note.id)
    note.actions = []
    note.outcome = outcome
    this.#save()
  }

  remove(id) {
    this.#runs.delete(id)
    this.inbox = this.inbox.filter((n) => n.id !== id)
    this.#save()
  }

  show(on = true) {
    this.open = on
    if (on) this.unread = 0
  }

  #save() {
    try {
      localStorage.setItem(KEY, JSON.stringify(this.inbox.map(({ actions, ...n }) => n)))
    } catch {}
  }
}

const firstLine = (t) => {
  const s = String(t).split('\n')[0]
  return s.length > 90 ? s.slice(0, 87) + '...' : s
}

export const notes = new Notes()
