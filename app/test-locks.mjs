// The clicking for test-locks.sh (tools/cdp.mjs).
process.env.NODE_TLS_REJECT_UNAUTHORIZED = '0'
process.removeAllListeners('warning'); process.on('warning', () => {})
import fs from 'node:fs'
import { execFileSync } from 'node:child_process'
import { cdp, until, q, btn } from './tools/cdp.mjs'
import { client } from './tools/client.mjs'
const [port, out, part, T, port2, R] = process.argv.slice(2)
let bad = 0
const check = (what, ok, more = '') => (console.log(`${ok ? 'ok   ' : 'WRONG'} ${what}${!ok && more ? ` (${typeof more === 'string' ? more : JSON.stringify(more)})` : ''}`), ok || bad++, ok)
setTimeout(() => (console.log('WRONG: it took over a minute'), process.exit(1)), 80000)
const A = cdp(port, out), B = port2 && cdp(port2, out)
const mainOf = async (c) => c.page(await until(async () => (await c.list()).find((t) => t.url.startsWith('file:')), 15000))
const a = await mainOf(A)
const box = `document.querySelector('textarea[placeholder^="Message "]')`
const say = async (p, words) => { await until(() => p.run(`return !!${box} && !${box}.disabled`)); await p.type(box, words); await p.key('Enter') }
const shows = (p, words, ms) => until(() => p.run(`return [...document.querySelectorAll('.msg')].some(m=>m.textContent.includes(${JSON.stringify(words)}))`), ms)
const settings = async (section) => {
  await a.mouse(`document.querySelector('.srvgear')`) // (the server's own window)
  const s = await A.page(await until(async () => (await A.list()).find((t) => t.url === 'about:blank')))
  await until(() => s.run(`return !!${btn(section)}`)); await s.mouse(btn(section))
  return s
}

if (part === 'first') {
  await say(a, 'said before anyone came: pomegranate')
  check('the owner can write at once', await shows(a, 'pomegranate'))
  const s = await settings('Joining and invites')
  const link = await until(() => s.run(`return [...document.querySelectorAll('.link')].map(e=>e.textContent.trim().split(' ')[0]).find(t=>/#.+&k=/.test(t))`))
  check('Settings shows the link, with its secret', link)
  await s.shot('inviting'); fs.writeFileSync(T + '/link', link || '')
  await s.run('window.close()').catch(() => {})
}
if (part === 'both') {
  const b = await mainOf(B)
  check('who joins by it reads what was said before', await shows(b, 'pomegranate', 12000))
  await say(b, 'hello Olive, a word to look for: tangerine')
  check('and is read', await shows(a, 'tangerine'))
  // A reaction, a reply, an edit, a poll, a file.
  await a.run(`const m=[...document.querySelectorAll('.msg')].find(m=>m.textContent.includes('tangerine')); m.dispatchEvent(new MouseEvent('contextmenu',{bubbles:true,cancelable:true,clientX:400,clientY:300,view:window}))`)
  await until(() => a.run(`return !!document.querySelector('.menu .emojis button')`)); await a.mouse(`document.querySelector('.menu .emojis button')`)
  check('a reaction arrives', await until(() => b.run(`return [...document.querySelectorAll('.msg')].find(m=>m.textContent.includes('tangerine')).textContent.includes('👍')`)))
  await a.run(`const m=[...document.querySelectorAll('.msg')].find(m=>m.textContent.includes('tangerine')); m.dispatchEvent(new MouseEvent('contextmenu',{bubbles:true,cancelable:true,clientX:400,clientY:300,view:window}))`)
  await until(() => a.run(`return !!${btn('Reply', q('.menu'))}`)); await a.mouse(btn('Reply', q('.menu'))); await say(a, 'an answer: kumquat')
  check('a reply shows what it answers', await until(() => b.run(`const m=[...document.querySelectorAll('.msg')].find(m=>m.textContent.includes('kumquat')); return m?.querySelector('.quote')?.textContent.includes('tangerine')`)))
  await a.mouse(`document.querySelector('button[title="Make a poll"]')`); await a.type(q('.pq'), 'Which fruit?')
  await a.type(`document.querySelectorAll('.po input')[0]`, 'papaya'); await a.type(`document.querySelectorAll('.po input')[1]`, 'lychee'); await a.mouse(btn('Post poll'))
  check('a poll arrives with its answers', await shows(b, 'lychee') && await shows(b, 'Which fruit?'))
  await b.run(`[...document.querySelectorAll('.msg button, .msg label')].find(x=>x.textContent.includes('papaya')).click()`)
  check('a vote counts', await until(() => a.run(`return /papaya[\\s\\S]*1/.test([...document.querySelectorAll('.msg')].find(m=>m.textContent.includes('papaya')).textContent)`)))
  await a.run(`const dt=new DataTransfer(); dt.items.add(new File(['the words in the file: persimmon'],'fruit list.txt',{type:'text/plain'})); document.querySelector('.messages').dispatchEvent(new DragEvent('drop',{bubbles:true,cancelable:true,dataTransfer:dt}))`)
  await until(() => a.run(`return !${btn('Send')}?.disabled`)); await wait(300); await a.mouse(btn('Send'))
  check('a file arrives under its name', await shows(b, 'fruit list.txt', 10000))
  // Searching, on this PC.
  await b.run(`document.querySelector('button[title*="earch"]').click()`); await until(() => b.run(`return !!document.querySelector('input[placeholder^="Words"]')`))
  await b.type(`document.querySelector('input[placeholder^="Words"]')`, 'from:theo tangerine'); await b.key('Enter')
  check('searching finds it', await until(() => b.run(`return [...document.querySelectorAll('.fitem')].some(f=>f.textContent.includes('tangerine')) && document.querySelectorAll('.fitem').length===1`)), await b.run(`return document.querySelectorAll('.fitem').length`))
  await a.shot('chat'); await b.key('Escape')
  // Private rooms, made in the dialog: with a password, and for someone picked.
  const room = async (name, kind, more) => {
    await a.mouse(`document.querySelector('button[title="Add a room"], button[title^="Add a room"], button[title*="room" i].add, .rooms button[title*="Add" i]')`)
    await until(() => a.run(`return !!document.querySelector('.dialog input[maxlength="32"]')`)); await a.type(q('.dialog input[maxlength="32"]'), name)
    await a.mouse(`[...document.querySelectorAll('.dialog .opt')].find(o=>o.textContent.includes(${JSON.stringify(kind)}))`); await more()
    await a.shot('dialog-' + name); await a.mouse(`document.querySelector('.dialog button.primary')`)
    await until(() => a.run(`return document.querySelector('textarea[placeholder^="Message #${name}"]')`))
  }
  const go = (p, name) => p.run(`[...document.querySelectorAll('.rooms button, .rooms [role=button]')].find(r=>r.textContent.includes(${JSON.stringify(name)}))?.click()`)
  await room('cave', 'with a password', () => a.type(q('.dialog input[type=password]'), 'open sesame'))
  await say(a, 'in the cave: ackee'); check('a room with a password can be written in', await shows(a, 'ackee', 15000))
  await until(() => b.run(`return document.body.innerText.includes('cave')`)); await go(b, 'cave')
  await until(() => b.run(`return !!document.querySelector('.locked input')`))
  await b.type(q('.locked input'), 'sesame'); await b.key('Enter'); await b.run(`document.querySelector('.locked form').requestSubmit()`)
  check('a wrong password is refused', await until(() => b.run(`return /wrong room password/i.test(document.body.innerText)`)) && await b.run(`return !!document.querySelector('.locked')`))
  await b.type(q('.locked input'), 'open sesame'); await b.run(`document.querySelector('.locked form').requestSubmit()`)
  check('the right one opens it, and what was said', await shows(b, 'ackee', 15000), await b.run(`return document.body.innerText.slice(-300)`))
  await room('nook', 'members I pick', () => a.mouse(`[...document.querySelectorAll('.dialog .list label')].find(l=>l.textContent.includes('Theo'))`))
  await say(a, 'just us two: feijoa'); await until(() => b.run(`return document.body.innerText.includes('nook')`)); await go(b, 'nook')
  check('a room for someone picked opens for them', await shows(b, 'feijoa', 15000)); await b.shot('nook')
  await go(a, 'Lobby'); await go(b, 'Lobby'); await until(() => a.run(`return document.querySelector('textarea[placeholder^="Message #Lobby"]')`))
  const disk = execFileSync('sh', ['-c', 'cat "$1"/d/eris.db "$1"/d/eris.db-wal "$1"/d/files/* 2>/dev/null; cat "$1"/server.log', '-', T], { maxBuffer: 1 << 28 }).toString('latin1')
  const found = ['pomegranate', 'tangerine', 'kumquat', 'papaya', 'lychee', 'Which fruit', 'fruit list', 'persimmon', 'ackee', 'feijoa', 'sesame'].filter((w) => disk.includes(w))
  check('the server has none of it on its disk', !found.length, found)
  // Private.
  const s = await settings('Joining and invites'); await s.send('Page.enable')
  s.mouse(`[...document.querySelectorAll('.opt')].find(o=>o.textContent.includes('Private')).querySelector('input')`)
  const ask = await s.event('Page.javascriptDialogOpening')
  check('going private asks first', /private/i.test(ask?.message || '')); await s.send('Page.handleJavaScriptDialog', { accept: true })
  check('then it is private, with no link for all', await until(() => s.run(`return [...document.querySelectorAll('.opt')].find(o=>o.textContent.includes('Private')).querySelector('input').checked && !document.querySelector('.link')`)))
  await s.mouse(btn('Make a permanent invite'))
  const inv = await until(() => s.run(`return [...document.querySelectorAll('.link')].map(e=>e.textContent.trim().split(' ')[0]).find(t=>/#.+&k=/.test(t))`))
  check('an invite is made', inv); await s.shot('private')
  const [, pin, secret] = /#([^&]+)&k=(\S+)/.exec(inv)
  const who = async (as) => { const c = await client({ base: 'https://127.0.0.1:7375', server: pin, slow: 0 }); await c.join(as); return c.open() }
  const old = /&k=(\S+)/.exec(fs.readFileSync(T + '/link', 'utf8'))[1]
  check('the old link lets nobody in', await who({ name: 'Nosy', secret: old }).then(() => false, () => true))
  const nan = await who({ name: 'Nan', secret }); await until(async () => nan.vault.state === 'open')
  const kept = await nan.history(1)
  check('the invited one is in, and reads what is kept', kept.some((m) => m.text.includes('pomegranate')), kept.map((m) => m.text))
  await nan.say(1, 'thanks for the invite: rambutan'); check('and is read', await shows(a, 'rambutan') && await shows(b, 'rambutan'))
  await s.run('window.close()').catch(() => {})
  // Something put there by whoever runs the server.
  await say(b, 'and one more: mangosteen'); await shows(a, 'mangosteen')
  nan.close()
}
if (part === 'again') {
  const b = await mainOf(B)
  check('started again, it all opens', await shows(b, 'pomegranate', 15000) && await shows(b, 'mangosteen') && await shows(b, 'lychee'))
  check('nothing says it is not locked, or a copy', !(await b.run(`return !!document.querySelector('.notlocked')`)))
  await say(b, 'back again: durian'); check('and goes on', await shows(a, 'durian'))
  await b.shot('again')
}
function wait(ms) { return new Promise((r) => setTimeout(r, ms)) }
process.exit(bad ? 1 : 0)
