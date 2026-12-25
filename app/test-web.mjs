// The clicking for test-web.sh.
process.env.NODE_TLS_REJECT_UNAUTHORIZED = '0'
process.removeAllListeners('warning'); process.on('warning', () => {})
import fs from 'node:fs'
import http from 'node:http'
import https from 'node:https'
import path from 'node:path'
import { cdp, until, q, btn } from './tools/cdp.mjs'
import { client } from './tools/client.mjs'
const [R, T, out, code, pin] = process.argv.slice(2)
let bad = 0
const check = (what, ok, more = '') => (console.log(`${ok ? 'ok   ' : 'WRONG'} ${what}${!ok && more ? ` (${typeof more === 'string' ? more : JSON.stringify(more)})` : ''}`), ok || bad++, ok)
setTimeout(() => (console.log('WRONG: it took over a minute'), process.exit(1)), 60000)
// The web client, as Cloudflare Pages serves it; and the server's door for
// browsers (a certificate of its own stands in for Let's Encrypt's).
const types = { '.html': 'text/html', '.js': 'text/javascript', '.css': 'text/css', '.wasm': 'application/wasm' }
http.createServer((req, res) => { const f = path.join(R, 'app/dist', new URL(req.url, 'http://x').pathname.replace(/\/$/, '/index.html')); fs.readFile(f, (e, b) => (res.writeHead(e ? 404 : 200, { 'Content-Type': types[path.extname(f)] || 'application/octet-stream' }), res.end(b || ''))) }).listen(8479, 'localhost')
const door = https.createServer({ key: fs.readFileSync(T + '/k.pem'), cert: fs.readFileSync(T + '/c.pem') }, (req, res) => {
  const cors = { 'access-control-allow-origin': 'http://localhost:8479', 'access-control-allow-headers': 'Authorization, Content-Type', 'access-control-allow-methods': 'GET, POST, PUT, PATCH, DELETE' }
  if (req.method === 'OPTIONS') return res.writeHead(204, cors), res.end()
  req.pipe(https.request({ host: '127.0.0.1', port: 7379, path: req.url, method: req.method, headers: req.headers }, (r) => (res.writeHead(r.statusCode, { ...r.headers, ...cors }), r.pipe(res))))
}).listen(8480, '127.0.0.1')
door.on('upgrade', (req, sock, head) => { const up = https.request({ host: '127.0.0.1', port: 7379, path: req.url, headers: req.headers }); up.on('upgrade', (r, s, h) => { sock.write('HTTP/1.1 101 Switching Protocols\r\n' + Object.entries(r.headers).map(([k, v]) => `${k}: ${v}`).join('\r\n') + '\r\n\r\n'); if (h.length) sock.write(h); if (head.length) s.write(head); s.pipe(sock).pipe(s); s.on('error', () => {}); sock.on('error', () => {}) }); up.end() })

const o = await client({ base: 'https://127.0.0.1:7379', server: pin, slow: 0 })
await o.join({ name: 'Olive', owner_code: code }); await o.open(); await until(async () => o.vault.state === 'open')
await o.say(1, 'said before: pomegranate')
const { list, page } = cdp(9379, out)
const b = await page(await until(async () => (await list())[0], 15000))
await b.send('Page.enable')
const go = async (secret) => { await b.send('Page.navigate', { url: 'about:blank' }); await b.send('Page.navigate', { url: `http://localhost:8479/?server=127.0.0.1%3A8480#k=${secret}` }); await until(() => b.run('return document.readyState==="complete" && location.host==="localhost:8479"')) }
const join = async (name) => { await until(() => b.run(`return !!${btn('Join')} && !!document.querySelector('.dialog input[maxlength="32"]')`)); await b.type(q('.dialog input[maxlength="32"]'), name); await b.run(`document.querySelector('.dialog').requestSubmit()`) }
const shows = (w, ms) => until(() => b.run(`return [...document.querySelectorAll('.msg')].some(m=>m.textContent.includes(${JSON.stringify(w)}))`), ms)
const box = `document.querySelector('textarea[placeholder^="Message "]')`
await go((await o.vault.link()).secret)
check('the browser link opens straight on joining that server', await until(() => b.run(`return /127.0.0.1/.test(document.querySelector('.dialog input')?.value || '')`)), await b.run('return document.body.innerText.slice(0,300)'))
check("the link's secret is gone from the address bar", !(await b.run('return location.href')).includes('k='))
await b.shot('join'); await join('Webb')
check('in with a name, and what was said before is read', await shows('pomegranate', 12000), await b.run('return document.body.innerText.slice(0,500)'))
await until(() => b.run(`return ${box} && !${box}.disabled`)); await b.type(box, 'from a browser: tangerine'); await b.key('Enter')
check('what the browser writes is read in the app', await until(async () => o.got.some((m) => m.text === 'from a browser: tangerine')), o.errors)
await o.say(1, 'back to the browser: kumquat'); check('and back', await shows('kumquat'))
await b.run(`const dt=new DataTransfer(); dt.items.add(new File(['persimmon words'],'web list.txt',{type:'text/plain'})); document.querySelector('.messages').dispatchEvent(new DragEvent('drop',{bubbles:true,cancelable:true,dataTransfer:dt}))`)
await until(() => b.run(`return !${btn('Send')}?.disabled`)); await b.run(`${btn('Send')}.click()`)
const f = (await until(async () => o.got.find((m) => m.files?.[0]?.name === 'web list.txt'), 10000))?.files[0]
const raw = f && Buffer.from(await (await fetch(`https://127.0.0.1:7379/api/files/${f.id}`)).arrayBuffer())
check('a file from the browser arrives, and is locked on the server', f && !raw.includes('persimmon'), f)
await b.shot('chat')
await b.send('Page.reload'); check('loaded again, it all opens', await shows('kumquat', 12000) && await shows('web list.txt'))
// A private server, by an invite, in a browser that never saw it.
await o.vault.setMode('private'); await o.say(1, 'now private: rambutan'); const inv = await o.vault.invite(1); await o.api('POST', '/api/invites', { code: inv.code, uses: 1, hours: 1 })
await b.run('localStorage.clear(); return 1'); o.close(); await go(inv.secret); await join('Nan')
check('a private server, by an invite, with nobody else online', await shows('rambutan', 15000), await b.run('return document.body.innerText.slice(0,500)'))
await b.shot('private')
process.exit(bad ? 1 : 0)
