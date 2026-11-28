// A question with a text answer, asked inside the window (AskBox.svelte in
// App.svelte): Electron doesn't support the browser's prompt(). ask()
// resolves to the answer, or null if cancelled.
class Ask {
  at = $state(null) // {question, value, resolve}

  ask(question, value = '') {
    this.at?.resolve(null)
    return new Promise((resolve) => (this.at = { question, value: String(value ?? ''), resolve }))
  }

  answer(v) {
    const a = this.at
    this.at = null
    a?.resolve(v)
  }
}

export const asker = new Ask()
export const ask = (q, v) => asker.ask(q, v)
