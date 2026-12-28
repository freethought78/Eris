// The clicking for test-shelf.sh (tools/cdp.mjs), after the host's app has put
// files in the Lobby: what the Matrix of 2026-12-28 found, as a person meets it.
import { DatabaseSync } from 'node:sqlite'
import { cdp, until, q, btn } from './tools/cdp.mjs'
process.removeAllListeners('warning'); process.on('warning', () => {})
const [port, out, T] = process.argv.slice(2)
let bad = 0
const check = (what, ok, more = '') => (console.log(`${ok ? 'ok   ' : 'WRONG'} ${what}${!ok && more ? ` (${typeof more === 'string' ? more : JSON.stringify(more)})` : ''}`), ok || bad++, ok)
setTimeout(() => (console.log('WRONG: it took over 60 s'), process.exit(1)), 60000)
const A = cdp(port, out)
const a = await A.page(await until(async () => (await A.list()).find((t) => t.url.startsWith('file:')), 15000))
await a.send('Page.enable')
const db = (sql) => { const d = new DatabaseSync(T + '/d/eris.db'); d.exec('PRAGMA busy_timeout = 3000'); try { return /^SELECT/.test(sql) ? d.prepare(sql).all() : d.exec(sql) } finally { d.close() } }
const row = (name) => `[...document.querySelectorAll('.files .row')].find(x=>x.querySelector('.name').textContent===${JSON.stringify(name)})`
const has = (js, ms) => until(() => a.run(`return !!${js}`), ms)
const answer = async (p, yes) => { const d = await p.event('Page.javascriptDialogOpening'); await p.send('Page.handleJavaScriptDialog', { accept: yes }); return d?.message || '' }
const roomMenu = async (name) => { await a.run(`const e=[...document.querySelectorAll('.rooms .room')].find(x=>x.textContent.includes(${JSON.stringify(name)})); const r=e.getBoundingClientRect(); e.dispatchEvent(new MouseEvent('contextmenu',{bubbles:true,cancelable:true,clientX:r.x+30,clientY:r.y+8,view:window}))`); await has(q('.menu button')) }
const settings = async (name) => { await roomMenu(name); await a.mouse(btn('Room settings', q('.menu'))); await has(btn('Delete room')) }

// 1. A second island.png, moved to where the first is.
await a.run(`const d=new DataTransfer(); d.items.add(new File(['another'],'island.png',{type:'image/png'})); const i=document.querySelector('.files input[type=file]'); i.files=d.files; i.dispatchEvent(new Event('change',{bubbles:true}))`)
await has(row('island.png'))
await a.mouse(`${row('island.png')}.querySelector('.more')`); await a.mouse(btn('Move', q('.menu')))
await a.mouse(row('Maps')); await has(btn('Put island.png here')); await a.mouse(btn('Put island.png here'))
check('two of the same name: the one moved in gets a number', await has(row('island (2).png')) && await has(row('island.png')))
await a.mouse(q('.crumb')); await has(row('Maps'))

// 2. The folder's role is deleted.
await a.mouse(q('.srvgear'))
const s = await A.page(await until(async () => (await A.list()).find((t) => /: settings - Eris/.test(t.title)))); await s.send('Page.enable')
await until(() => s.run(`return !!${btn('Roles')}`)); await s.mouse(btn('Roles'))
await until(() => s.run(`return !!${btn('Crew')}`)); await s.mouse(btn('Crew')); await until(() => s.run(`return !!${btn('Delete role')}`))
s.mouse(btn('Delete role')); await Promise.race([answer(s, true), until(async () => !(await s.run(`return !!${btn('Crew')}`)))])
check("its folder isn't for the role any more, nor open to everyone", await until(async () => db("SELECT see FROM shelf WHERE see != ''").map((x) => x.see).join() === '[0]'))
await a.mouse(`${row('Maps')}.querySelector('.more')`); await a.mouse(btn('Who it is for', q('.menu')))
check('and choosing whom it is for says so', await has(`/has been deleted, so now only those who manage files can/.exec(document.querySelector('.who')?.textContent||'')`) || (await a.run(`return document.querySelector('.who')?.textContent`)))
await a.shot('files-role-gone'); await a.mouse(btn('Save', q('.who')))
check('with none ticked it is open again', await until(async () => !db("SELECT see FROM shelf WHERE see != ''").length))

// 3. A lower storage limit, with a big file in the chat (as far as the server knows).
db("INSERT INTO files (id, message_id, member_id, name, type, size, at) VALUES ('big-chat-file', 999999, 1, 'x', 'x', 2147483648, 1)")
await s.mouse(btn('The server')); const total = `[...document.querySelectorAll('.numrow input')].at(-1)`
await until(() => s.run(`return !!${total}`))
const lower = async (gb) => { await s.run(`const i=${total}; i.value=${gb}; i.dispatchEvent(new Event('input',{bubbles:true}))`); s.mouse(btn('Save', `${total}.closest('.numrow').parentElement`)) }
await lower(1); const asked = await answer(s, false)
check('lowering the total says what would go', /the oldest file in the chats would be deleted now \(2\.0 GB\)/.test(asked), asked)
await A.wait(400); check('no: nothing went', db("SELECT 1 FROM files WHERE id = 'big-chat-file'").length === 1)
await lower(1); await answer(s, true)
check('yes: it goes at once', await until(async () => !db("SELECT 1 FROM files WHERE id = 'big-chat-file'").length))
await lower(5); await A.wait(500)
const kept = db('SELECT id, size FROM files WHERE shelf != 0 LIMIT 1')[0]
db(`UPDATE files SET size = 3221225472 WHERE id = '${kept.id}'`)
await lower(1); check('never below what stays', await until(() => s.run(`return /Files keep 3\.0 GB, and stay/.test(document.body.textContent)`)))
db(`UPDATE files SET size = ${kept.size} WHERE id = '${kept.id}'`)

// 4. Deleting the room, with all it keeps.
await a.mouse(q('.rooms .add')); await has(q('.dialog input')); await a.type(q('.dialog input'), 'Second'); await a.mouse(btn('Add room'))
await has(`[...document.querySelectorAll('.rooms .room')].find(x=>x.textContent.includes('Second'))`)
await settings('Lobby'); a.mouse(btn('Delete room'))
check('it shows which files go', await has(q('[role=alertdialog] li')))
const list = await a.run(`return [...document.querySelectorAll('[role=alertdialog] .name')].map(x=>x.textContent)`)
check('every one, with its folder', list.join() === 'big one.zip,from Player.txt,Maps / island (2).png,Maps / island.png,notes.txt', list); await a.shot('room-remove')
await a.mouse(btn('Cancel', q('[role=alertdialog]')))
check('no: the room and its files are there', !(await a.run(`return !!${q('[role=alertdialog]')}`)) && db('SELECT COUNT(*) n FROM shelf')[0].n === 6 && db("SELECT 1 FROM rooms WHERE name = 'Lobby'").length === 1)
a.mouse(btn('Delete room')); await has(q('[role=alertdialog] li')); await a.mouse(btn('Delete the room and its 5 files'))
check('yes: the room goes, and all its files with it', await until(async () => !db("SELECT 1 FROM rooms WHERE name = 'Lobby'").length && !db('SELECT 1 FROM shelf').length && !db('SELECT 1 FROM files').length))
await settings('Second'); a.mouse(btn('Delete room')); await answer(a, false)
check('a room that keeps nothing asks as before', await until(() => a.run(`return !!${btn('Delete room')}`)))
process.exit(bad ? 1 : 0)
