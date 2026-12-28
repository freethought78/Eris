// Clicking and typing in the real app from a test, through Chromium's own
// debugging port (--remote-debugging-port), as a person would.
import fs from 'node:fs'
const wait = (ms) => new Promise((r) => setTimeout(r, ms))
export const cdp = (port, out) => {
  const list = async () => (await (await fetch(`http://127.0.0.1:${port}/json`)).json()).filter((t) => t.type === 'page')
  async function page(t) {
    const ws = new WebSocket(t.webSocketDebuggerUrl)
    await new Promise((r) => (ws.onopen = r))
    let id = 0
    const asked = new Map()
    const events = []
    ws.onmessage = (m) => { const d = JSON.parse(m.data); d.method ? events.push(d) : asked.get(d.id)?.(d.result ?? d) }
    const event = (method) => until(async () => { const i = events.findIndex((e) => e.method === method); return i >= 0 && events.splice(i, 1)[0].params }) // (each once)
    const send = (method, params = {}) => Promise.race([wait(10000).then(() => ({ late: method })), new Promise((r) => (asked.set(++id, r), ws.send(JSON.stringify({ id, method, params }))))])
    const run = async (js) => { const r = await send('Runtime.evaluate', { expression: `(async()=>{${js}})()`, awaitPromise: true, userGesture: true, returnByValue: true }); if (r.exceptionDetails) throw new Error(js + ': ' + r.exceptionDetails.exception?.description); return r.result?.value }
    // Where to click: once it's there to be clicked, standing still and with
    // nothing over it (a menu that's still appearing moves), or after 2 s as it is.
    const at = async (sel) => run(`const e=${sel}; e.scrollIntoView({block:'center'}); const spot=()=>{const b=e.getBoundingClientRect(); return [b.x+b.width/2,b.y+b.height/2]}; const pause=()=>new Promise(r=>setTimeout(r,40));
      for (let i=0,was=''; i<50; i++) { const p=spot(), t=document.elementFromPoint(...p); if (String(p)===was && t && (t===e || e.contains(t) || t.contains(e))) return p; was=String(p); await pause() } return spot()`)
    const mouse = async (sel, button = 'left', clickCount = 1) => { const [x, y] = await at(sel); for (const type of ['mousePressed', 'mouseReleased']) await send('Input.dispatchMouseEvent', { type, x, y, button, clickCount }) }
    const key = async (k, code = k) => { for (const type of ['keyDown', 'keyUp']) await send('Input.dispatchKeyEvent', { type, key: k, code }) }
    const shot = async (name) => fs.writeFileSync(`${out}/${name}.png`, Buffer.from((await send('Page.captureScreenshot')).data, 'base64'))
    const type = async (sel, words) => { await mouse(sel); await send('Input.insertText', { text: words }) }
    return { send, run, mouse, key, shot, event, type }
  }
  return { list, page, wait }
}
export const until = async (f, ms = 8000) => { for (const end = Date.now() + ms; Date.now() < end; await wait(100)) { const r = await f().catch(() => null); if (r) return r } return null }
export const q = (s) => `document.querySelector(${JSON.stringify(s)})`
export const btn = (t, root = 'document') => `[...${root}.querySelectorAll('button')].find(b=>b.textContent.trim().startsWith(${JSON.stringify(t)}))`

