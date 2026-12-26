// The clicking for test-belong.sh (tools/cdp.mjs).
process.env.NODE_TLS_REJECT_UNAUTHORIZED = '0'
process.removeAllListeners('warning'); process.on('warning', () => {})
import { DatabaseSync } from 'node:sqlite'
import { cdp, until, q, btn } from './tools/cdp.mjs'
import { client } from './tools/client.mjs'
const [p1, p2, out, T] = process.argv.slice(2)
let bad = 0
const check = (what, ok, more = '') => (console.log(`${ok ? 'ok   ' : 'WRONG'} ${what}${!ok && more ? ` (${typeof more === 'string' ? more : JSON.stringify(more)})` : ''}`), ok || bad++, ok)
setTimeout(() => (console.log('WRONG: it took over 80 s'), process.exit(1)), 80000)
const A = cdp(p1, out), B = cdp(p2, out)
const mainOf = async (c) => c.page(await until(async () => (await c.list()).find((t) => t.url.startsWith('file:')), 15000))
const a = await mainOf(A), b = await mainOf(B)
for (const p of [a, b]) await p.send('Page.enable')
const db = (sql) => { const d = new DatabaseSync(T + '/d/eris.db', { readOnly: true }); try { return d.prepare(sql).all() } finally { d.close() } }
const items = (p) => until(() => p.run(`const l=[...document.querySelectorAll('.menu button')].map(b=>b.textContent+(b.disabled?' (off)':'')); return l.length && l`))
const rightClick = async (p, at) => { await p.run(`const e=${at}; const r=e.getBoundingClientRect(); e.dispatchEvent(new MouseEvent('contextmenu',{bubbles:true,cancelable:true,clientX:r.x+30,clientY:r.bottom-20,view:window}))`); return items(p) }
const shut = (p) => p.run(`document.querySelector('.menu')?.previousElementSibling.click()`)
const answer = async (p, yes = true) => { const d = await p.event('Page.javascriptDialogOpening'); await p.send('Page.handleJavaScriptDialog', { accept: yes }); return d?.message || '' }
const choices = (p, n) => p.run(`return [...document.querySelectorAll('.invitebox select')][${n}].innerText.split('\\n').filter(Boolean)`)
const winOf = async (c) => c.page(await until(async () => (await c.list()).find((t) => /: settings - Eris/.test(t.title))))
const list = q('.rooms .list'), icon = q('nav.servers .icon'), room = q('.rooms .room')
await until(() => b.run(`return !!${icon} && !!document.querySelector('.msg, .chat')`)); await until(() => b.run(`return !!document.querySelector('.srvgear')`), 15000)

// 1. The three places.
const empty = await rightClick(a, list)
check('a right-click where the rooms list is empty offers both', empty?.join() === 'Invite someone...,Server settings...', empty); await a.shot('menu-list'); await shut(a)
const onRoom = await rightClick(a, room)
check('and on a room, after its own', onRoom?.slice(-2).join() === 'Invite someone...,Server settings...' && onRoom.length > 4, onRoom); await shut(a)
const onIcon = await rightClick(a, icon)
check("and on the server's icon; its owner can't just leave", onIcon?.join() === 'Invite someone...,Server settings...,Leave (make someone else the owner first) (off),Take off my list...', onIcon); await a.shot('menu-icon')

// 2. An invite, right there.
await a.mouse(btn('Invite someone', q('.menu')))
await until(() => a.run(`return !!document.querySelector('.invitebox select')`))
check('the owner may choose anything', (await choices(a, 0)).length === 5 && (await choices(a, 1)).at(-1) === 'any number of people', [await choices(a, 0), await choices(a, 1)])
await a.shot('invite-box'); await a.mouse(btn('Make the link', q('.invitebox')))
check('the link is made', await until(() => a.run(`return /#.+&k=/.test(document.querySelector('.invitebox .link')?.textContent||'')`))); await a.shot('invite-made')
await a.mouse(btn('Done', q('.invitebox')))
const theirs = await until(async () => { const l = await rightClick(b, icon); if (l?.includes('Leave server...')) return l; await shut(b) }, 12000) // (once the server's key has come)
check('an ordinary member of a new public server: invite, leave', theirs?.includes('Invite someone...') && theirs.includes('Leave server...'), theirs)
await b.mouse(btn('Invite someone', q('.menu'))); await until(() => b.run(`return !!document.querySelector('.invitebox select')`))
check('within what everyone may: one person, up to a day', (await choices(b, 0)).join() === '1 hour,1 day' && (await choices(b, 1)).join() === '1 person', [await choices(b, 0), await choices(b, 1)])
await b.mouse(btn('Make the link', q('.invitebox')))
const link = await until(() => b.run(`return /#.+&k=/.test(document.querySelector('.invitebox .link')?.textContent||'') && document.querySelector('.invitebox .link').textContent`))
const [, pin, secret] = /#([^&]+)&k=(\S+)/.exec(link || '#x&k=y')
const nan = await client({ base: 'https://127.0.0.1:7377', server: pin, slow: 0 }); await nan.join({ name: 'Nan', secret }); await nan.open()
check('it lets someone in', await until(async () => nan.vault.state === 'open')); await b.mouse(btn('Done', q('.invitebox')))

// 3. Limits by role, in the server's window.
await a.mouse(q('.srvgear')); const s = await winOf(A)
await until(() => s.run(`return !!${btn('Roles')}`)); await s.shot('server')
await s.mouse(btn('Joining and invites')); check('its owner sees whose invites work now', await until(() => s.run(`return document.querySelectorAll('.inv').length >= 1`)), await s.run('return document.body.innerText.slice(0,600)')); await s.shot('joining')
await s.mouse(btn('Roles')); await until(() => s.run(`return document.querySelectorAll('.limits select').length === 2`))
await s.run(`const l=document.querySelector('.limits select'); l.selectedIndex=[...l.options].findIndex(o=>o.textContent==='7 days'); l.dispatchEvent(new Event('change',{bubbles:true}))`)
await s.mouse(btn('Save')); await s.shot('roles')
check('a wider limit reaches everyone at once', await until(async () => { await rightClick(b, list); await b.mouse(btn('Invite someone', q('.menu'))); await until(() => b.run(`return !!document.querySelector('.invitebox select')`), 1000); const l = await choices(b, 0); await b.mouse(btn('Cancel', q('.invitebox'))); return l.includes('7 days') }))

// 4. Leaving, and staying.
await rightClick(b, icon); b.mouse(btn('Leave server', q('.menu')))
check('leaving asks first', /in 7 days, on all your devices/.test(await answer(b)))
check('then a line says when, with a way back', await until(() => b.run(`return /You leave this server on/.test(document.querySelector('.toasts').textContent) && !!${btn('Stay')}`))); await b.shot('leaving')
check('the server knows the day', await until(async () => db("SELECT leaving FROM members WHERE name = 'Theo'")[0].leaving > Date.now() / 1000 + 6 * 86400))
await b.mouse(btn('Stay', q('.toasts')))
check('staying takes it back', await until(async () => !db("SELECT leaving FROM members WHERE name = 'Theo'")[0].leaving && !(await b.run(`return /You leave this server/.test(document.body.textContent)`))))

// 5. Somebody else's.
await rightClick(a, `[...document.querySelectorAll('.members .m')].find(m=>m.textContent.includes('Theo'))`)
a.mouse(btn('Make owner', q('.menu')))
check('handing it over asks first', /You become an administrator/.test(await answer(a)))
check('he is the owner now', await until(() => b.run(`return /\\(Owner\\)/.test(document.querySelector('header').textContent)`)) && !(await a.run(`return /\\(Owner\\)/.test(document.querySelector('header').textContent)`)))
check("the old owner's window keeps what an administrator has", await until(() => s.run(`return !${btn('The server')} && !!${btn('Roles')}`)))
const now = await rightClick(a, icon); check('and she may leave', now?.includes('Leave server...'), now); await shut(a)
await b.mouse(q('.srvgear')); const s2 = await winOf(B)
check("the new owner's has the server itself, with who is long gone", await until(() => s2.run(`return !!${btn('The server')} && /Members long gone/.test(document.body.textContent)`)))
await s2.run(`[...document.querySelectorAll('h3')].find(h=>/long gone/.test(h.textContent)).scrollIntoView()`); await s2.shot('long-gone')

// 6. Off the list; and really left: her day comes (said by her account on
// another device), and it goes off the list by itself.
await rightClick(a, icon); a.mouse(btn('Take off my list', q('.menu')))
const words = await answer(a, false); check('taking a server off the list says you stay a member', /You stay a member/.test(words) && !/new member/.test(words), words)
const id = await a.run(`return window.eris.identityLoad()`)
const other = await client({ base: 'https://127.0.0.1:7377', server: pin, slow: 0, seed: new Uint8Array(Buffer.from(id.priv, 'base64url').subarray(-32)) })
other.token = (await other.api('POST', '/api/key/login', await other.proof())).json.token; await other.open()
await until(async () => other.vault.state === 'open'); await other.vault.leaving(0)
check('once she has left, the server is off her list', await until(() => a.run(`return document.querySelectorAll('nav.servers .icon:not(.add)').length === 0`)), await a.run('return document.body.innerText.slice(0,300)'))
await a.shot('left'); check('and its settings window is closed', await until(async () => (await A.list()).length === 1))
check('the server let her go', db("SELECT removed FROM members WHERE name = 'Olive'")[0].removed === 1)

// 7. Someone nobody has seen for years: cleared out as soon as an
// administrator's Eris is here, with nobody asked anything.
nan.close(); await until(async () => !db("SELECT leaving FROM members WHERE name = 'Olive'")[0].leaving)
const w = new DatabaseSync(T + '/d/eris.db'); w.exec('PRAGMA busy_timeout=3000'); w.exec("UPDATE members SET last_day = 9000, joined = 777600000 WHERE name = 'Nan'"); w.close()
await b.run('location.reload()').catch(() => {})
check('someone long gone is cleared out by itself', await until(async () => db("SELECT removed FROM members WHERE name = 'Nan'")[0].removed === 1, 15000))
const b2 = await mainOf(B)
check('and nothing went wrong for the owner', await until(() => b2.run(`return !!document.querySelector('.srvgear') && !document.querySelector('.banner.bad') && !/Nan/.test(document.querySelector('.members')?.textContent || 'Nan')`)), await b2.run('return document.body.innerText.slice(0,400)'))
process.exit(bad ? 1 : 0)
