// A question with a text answer, asked inside the window (AskBox.svelte in
// App.svelte): Electron doesn't support the browser's prompt(). ask()
// resolves to the answer, or null if cancelled.
import { front } from './windows.js'

class Ask {
  at = $state.raw(null) // {question, value, resolve, win: the window that asks}

  ask(question, value = '') {
    this.at?.resolve(null)
    return new Promise((resolve) => (this.at = { question, value: String(value ?? ''), resolve, win: front() }))
  }

  answer(v) {
    const a = this.at
    this.at = null
    a?.resolve(v)
  }
}

export const asker = new Ask()
export const ask = (q, v) => asker.ask(q, v)
