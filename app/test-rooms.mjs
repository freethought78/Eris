// The clicking for test-rooms.sh (tools/cdp.mjs): what the Matrix of
// 2026-12-29 found in rooms, as a person meets it.
import { DatabaseSync } from 'node:sqlite'
import { cdp, until, q, btn } from './tools/cdp.mjs'
process.removeAllListeners('warning'); process.on('warning', () => {})
const [T, out] = process.argv.slice(2)
let bad = 0
const check = (what, ok, more = '') => (console.log(`${ok ? 'ok   ' : 'WRONG'} ${what}${!ok && more !== '' ? ` (${typeof more === 'string' ? more : JSON.stringify(more)})` : ''}`), ok || bad++, ok)
setTimeout(() => (console.log('WRONG: it took over 110 s'), process.exit(1)), 110000)
const H = cdp(9385, out), P = cdp(9386, out)
const main = async (X) => X.page(await until(async () => (await X.list()).find((t) => t.url.startsWith('file:')), 20000))
const h = await main(H), p = await main(P)
await h.send('Page.enable'); await p.send('Page.enable')
const all = (sql) => { const d = new DatabaseSync(T + '/d/eris.db'); d.exec('PRAGMA busy_timeout = 3000'); try { return /^SELECT/.test(sql) ? d.prepare(sql).all() : d.exec(sql) } finally { d.close() } }
const has = (x, js, ms) => until(() => x.run(`return !!(${js})`), ms)
const not = (x, js, ms) => until(() => x.run(`return !(${js})`), ms)
const room = (name) => `[...document.querySelectorAll('.rooms .room')].find(x=>x.textContent.includes(${JSON.stringify(name)}))`
const talker = (name) => `[...document.querySelectorAll('.talker:not(.away)')].find(t=>t.textContent.includes(${JSON.stringify(name)}))`
const lit = (x, name, ms = 12000) => has(x, `${talker(name)}?.classList.contains('speaking')`, ms)
const told = (x, words) => has(x, `[...document.querySelectorAll('.toasts > *')].some(t=>t.textContent.includes(${JSON.stringify(words)}))`)
const careful = (x) => x.run(`return /Careful/.test(document.querySelector('.toasts')?.textContent||'')`)
const menuOf = async (x, sel, name) => { await x.run(`const e=[...document.querySelectorAll('${sel}')].find(m=>m.textContent.includes(${JSON.stringify(name)})); const r=e.getBoundingClientRect(); e.dispatchEvent(new MouseEvent('contextmenu',{bubbles:true,cancelable:true,clientX:r.x+10,clientY:r.y+8,view:window}))`); await has(x, q('.menu button')) }
const settings = async (x, name) => { await menuOf(x, '.rooms .room', name); await x.mouse(btn('Room settings', q('.menu'))); await has(x, btn('Delete room')) }
const go = (x, name) => x.mouse(`${room(name)}.querySelector('.name')`)
const join = async (x, name) => { await go(x, name); await x.run(`${room(name)}.querySelector('.name').dispatchEvent(new MouseEvent('dblclick',{bubbles:true}))`) }
const leave = async (x) => { if (await x.run(`return !!${q('button.leave')}`)) await x.mouse(q('button.leave')); await not(x, q('button.leave')) }
const add = async (x, name, kind = 0, more = async () => {}) => { await x.mouse(q('.rooms .add')); await has(x, q('.dialog input')); await x.type(q('.dialog input'), name); if (kind) await x.mouse(`document.querySelectorAll('.dialog input[type=radio]')[${kind}]`); await more(); await x.mouse(btn('Add room')); await has(x, room(name)) }
await has(h, q('.rooms .room'), 20000); await has(p, q('.rooms .room'), 20000); await has(h, 'document.querySelectorAll(".members .m").length===2')

// 1. Two calls in a row.
const calls = []
for (const n of [1, 2]) {
  await menuOf(h, '.members .m', 'Player'); await h.mouse(btn('Call', q('.menu')))
  await has(p, btn('Accept')); await p.mouse(btn('Accept'))
  check(`call ${n}: they hear each other`, await lit(h, 'Player') && await lit(p, 'Host'))
  await h.type(q('textarea'), `words in call ${n}`); await h.key('Enter')
  check('and can write in it, with no warning', await has(p, `/words in call ${n}/.test(document.querySelector('.messages')?.textContent||'')`) && !(await careful(h)) && !(await careful(p)))
  calls.push(all("SELECT id FROM rooms WHERE private = 'list'")[0]?.id)
  if (n === 2) await h.shot('rooms-second-call')
  await leave(h); await leave(p); await until(async () => !all("SELECT 1 FROM rooms WHERE private = 'list'").length, 20000)
}
check('each with a number of its own', calls[1] > calls[0], calls)

// 2. A password room, with a call going on when somebody comes in.
await add(h, 'Den', 1, async () => { await has(h, q('.dialog input[type=password]')); await h.type(q('.dialog input[type=password]'), 'sesame') })
await join(h, 'Den'); await has(h, talker('Host'))
await has(p, room('Den')); await go(p, 'Den'); await has(p, q('.locked input')); await p.type(q('.locked input'), 'sesame'); await p.mouse(btn('Go in'))
check('coming in by the password, one sees who is in the call', await has(p, talker('Host')))
await join(p, 'Den'); check('and they hear each other', await lit(p, 'Host') && await lit(h, 'Player'))
await settings(h, 'Den'); await h.type(q('.dialog input[type=password]'), 'another'); await h.mouse(btn('Save', q('.dialog')))
check('another password: out of the call, and told', await told(p, "not in that private room any more") && await not(p, q('button.leave')) && await not(h, talker('Player'))); await leave(h)

// 3. A room for picked people: taken off the list during the call.
await add(h, 'Nook', 2, async () => { await has(h, q('.dialog .list input')); await h.mouse(q('.dialog .list input')) })
await has(p, room('Nook')); await join(h, 'Nook'); await join(p, 'Nook'); await lit(h, 'Player')
await settings(h, 'Nook'); await h.mouse(q('.dialog .list input')); await h.mouse(btn('Save', q('.dialog')))
check('taken off the list: out of the call, and the room is gone for them', await not(p, q('button.leave')) && await not(p, room('Nook')) && await not(h, talker('Player'))); await leave(h)

// 4. A room deleted during its call.
await add(h, 'Hall'); await has(p, room('Hall')); await join(p, 'Hall'); await has(h, talker('Player'))
await settings(h, 'Hall'); h.mouse(btn('Delete room')); await h.event('Page.javascriptDialogOpening'); await h.send('Page.handleJavaScriptDialog', { accept: true })
check('a room deleted during its call: the call is over, and says so', await told(p, 'its room was deleted') && await not(p, q('button.leave'))); await p.shot('rooms-deleted')

// 5. The last open room; and what somebody who only manages rooms may change.
await settings(h, 'Lobby'); h.mouse(btn('Delete room')); const d = await h.event('Page.javascriptDialogOpening'); await h.send('Page.handleJavaScriptDialog', { accept: true })
check('the last open room stays, and it says why', /open to everybody/.test(d?.message || ''), d?.message); await h.mouse(btn('Cancel', q('.dialog')))
all("INSERT INTO roles (id, name, position, perms, invite_hours, invite_uses) VALUES (900, 'Rooms', 5, 1024, 24, 1)"); all('INSERT INTO member_roles VALUES (2, 900)')
await p.send('Page.reload'); await H.wait(800); await has(p, room('Den'), 20000)
check("who manages rooms doesn't see a private room they aren't in", !(await p.run(`return !!${room('Nook')}`)))
await go(p, 'Den'); await has(p, q('.locked input')); await p.type(q('.locked input'), 'another'); await p.mouse(btn('Go in')); await not(p, q('.locked input'))
await settings(p, 'Den')
check("in one, they can change it, but not who's in it", await p.run(`return document.querySelector('.dialog fieldset').disabled && /Only Host says whether this room is private/.test(document.querySelector('.dialog').textContent)`)); await p.shot('rooms-not-yours')
await p.run(`const i=document.querySelector('.dialog input'); i.value='Cave'; i.dispatchEvent(new Event('input',{bubbles:true}))`); await p.mouse(btn('Save', q('.dialog')))
check('its name, say; and it stays as private as it was', await has(h, room('Cave')) && all("SELECT private FROM rooms WHERE name = 'Cave'")[0]?.private === 'password' && !(await p.run(`return !!${q('.locked input')}`)))
await p.type(q('textarea'), 'still in the cave'); await p.key('Enter'); await go(h, 'Cave')
check('and they go on writing in it', await has(h, `/still in the cave/.test(document.querySelector('.messages')?.textContent||'')`))
process.exit(bad ? 1 : 0)
