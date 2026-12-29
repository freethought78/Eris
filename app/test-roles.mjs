// The clicking for test-roles.sh (tools/cdp.mjs): what the Matrix of
// 2026-12-29 found in roles and permissions, as a person meets it.
import { DatabaseSync } from 'node:sqlite'
import { cdp, until, q, btn } from './tools/cdp.mjs'
process.removeAllListeners('warning'); process.on('warning', () => {})
const [T, out] = process.argv.slice(2)
let bad = 0
const check = (what, ok, more = '') => (console.log(`${ok ? 'ok   ' : 'WRONG'} ${what}${!ok && more !== '' ? ` (${typeof more === 'string' ? more : JSON.stringify(more)})` : ''}`), ok || bad++, ok)
setTimeout(() => (console.log('WRONG: it took over 110 s'), process.exit(1)), 110000)
const H = cdp(9383, out), P = cdp(9384, out)
const main = async (X) => X.page(await until(async () => (await X.list()).find((t) => t.url.startsWith('file:')), 20000))
const settings = async (X, x) => { await x.mouse(q('.srvgear')); const s = await X.page(await until(async () => (await X.list()).find((t) => /: settings - Eris/.test(t.title)))); await has(s, btn('Roles')); await s.mouse(btn('Roles')); await has(s, q('.perm input')); return s }
const h = await main(H), p = await main(P)
const one = (sql) => { const d = new DatabaseSync(T + '/d/eris.db'); d.exec('PRAGMA busy_timeout = 3000'); try { return d.prepare(sql).all()[0] } finally { d.close() } }
const has = (x, js, ms) => until(() => x.run(`return !!(${js})`), ms)
const not = (x, js, ms) => until(() => x.run(`return !(${js})`), ms)
await has(h, q('.rooms .room'), 20000); await has(p, q('.rooms .room'), 20000)
const s = await settings(H, h)
const perm = (name) => `[...document.querySelectorAll('.perm')].find(l=>l.querySelector('b')?.textContent===${JSON.stringify(name)}).querySelector('input')`
const saved = () => not(s, btn('Save') + '?.disabled===false')
const toggle = async (...names) => { for (const n of names) await s.mouse(perm(n)); await s.mouse(btn('Save')); await saved() }
const talker = (name) => `[...document.querySelectorAll('.talker')].find(t=>t.textContent.includes(${JSON.stringify(name)}))`
const lit = (x, name, ms = 6000) => has(x, `${talker(name)}?.classList.contains('speaking')`, ms)
const dark = async (x, name) => (await not(x, `${talker(name)}.classList.contains('speaking')`), !(await lit(x, name, 2500))) // (the fake microphone beeps once a second)
const bar = (x) => x.run(`return document.querySelector('.bar .where')?.textContent`)
const button = (says) => `[...document.querySelectorAll('.bar .buttons button')].find(b=>b.title.includes(${JSON.stringify(says)}))`
const told = (x, words) => has(x, `[...document.querySelectorAll('.toasts > *')].some(t=>t.textContent.includes(${JSON.stringify(words)}))`)

// 1. In a call: what's taken away ends at once, and is said.
await h.mouse(q('button.join')); await p.mouse(q('button.join'))
check('both in the call, the host hears the player', await lit(h, 'Player', 15000))
await p.mouse(button('Turn your camera on'))
check('their camera is on', await has(h, `${talker('Player')}?.querySelector('[title="Camera on"]')`))
await toggle('Speak')
check('Speak taken from everyone: the player is heard no more', await dark(h, 'Player'))
check('the host still is', await lit(p, 'Host'))
check('the player is told', /listening only/.test(await bar(p)) && await has(p, `${button("You can't speak in this room")}?.classList.contains('off')`), await bar(p))
check('and the others see it', await has(h, `${talker('Player')}?.querySelector('[title^="Can\\'t speak"]')`)); await p.shot('roles-listening')
await p.mouse(button('Share your screen'))
check('they share their screen', await has(h, `${talker('Player')}?.querySelector('.tune')`, 20000) && await has(p, button('Stop sharing'))); await p.shot('roles-sharing')
await toggle('Camera', 'Share screens and go live')
check('the share ends, and says why', await told(p, 'your share has ended') && await not(h, `${talker('Player')}.querySelector('.tune')`) && await not(p, button('Stop sharing')))
check('the camera goes off, and says why', await told(p, 'Your camera is off') && await not(h, `${talker('Player')}.querySelector('[title="Camera on"]')`))
check('its button is grey, with the reason, and so is sharing', await has(p, `${button("You can't use your camera in this room")}?.classList.contains('off')`) && await has(p, `${button("You can't share your screen in this room")}?.classList.contains('off')`))
await toggle('Join calls')
check('without Join calls they are out of the call, and told', await not(h, talker('Player')) && await told(p, "You're out of the call") && await not(p, q('button.leave')))
check('joining is grey, with the reason', await has(p, `[...document.querySelectorAll('button.join.off')].some(b=>/can't join calls in this room/.test(b.title))`)); await p.shot('roles-nocall')
await p.run(`const e=${q('.rooms .room .name')}; e.dispatchEvent(new MouseEvent('dblclick',{bubbles:true}))`)
check('a double-click says so too, and does nothing', await told(p, "You can't join calls in this room") && !(await p.run(`return !!${q('button.leave')}`)))
await toggle('Speak', 'Camera', 'Share screens and go live', 'Join calls')
await has(p, 'document.querySelector("button.join:not(.off)")'); await p.mouse(q('button.join'))
check('all given back: they are heard again', await lit(h, 'Player', 15000))

// 2. An Eris somebody changed, so that it speaks all the same: nobody plays it.
await p.send('Page.enable')
await p.send('Page.addScriptToEvaluateOnNewDocument', { source: `{const was=JSON.parse; JSON.parse=(...a)=>{const m=was(...a); for (const r of m?.rooms||[]) if (r.my_perms) r.my_perms|=64; return m}}` })
await p.send('Page.reload'); await P.wait(1500); await has(p, 'document.querySelector("button.join:not(.off)")', 20000)
await p.mouse(q('button.join')); await lit(h, 'Player', 15000); await toggle('Speak'); await H.wait(500)
check('a changed Eris sends its voice all the same', !/listening only/.test(await bar(p)) && await p.run(`return !document.querySelector('.bar .buttons button').classList.contains('off')`))
check("but the others' don't play it", await dark(h, 'Player'))
await toggle('Speak')
check('allowed again, they are heard', await lit(h, 'Player'))

// 3. @everyone in one room only, and files.
const roomSettings = async () => { await h.run(`const e=document.querySelector('.rooms .room'); const r=e.getBoundingClientRect(); e.dispatchEvent(new MouseEvent('contextmenu',{bubbles:true,cancelable:true,clientX:r.x+30,clientY:r.y+8,view:window}))`); await has(h, q('.menu button')); await h.mouse(btn('Room settings', q('.menu'))); await has(h, btn('Delete room')) }
await roomSettings(); await h.mouse(`[...document.querySelectorAll('.dialog button.link')].find(b=>/Permissions in this room/.test(b.textContent))`)
const tri = (name, which) => `[...document.querySelectorAll('.dialog .perm')].find(x=>x.querySelector('span').textContent===${JSON.stringify(name)}).querySelector('.tri .${which}')`
await has(h, q('.dialog .perm')); await h.mouse(tri('Mention @everyone', 'allow')); await h.mouse(tri('Attach files', 'deny')); await h.mouse(btn('Save', q('.dialog')))
check('without Attach files the + is grey', await has(p, `document.querySelector('button.attach.off')`))
await p.mouse(q('button.attach')); check('and says why', await told(p, "You can't attach files in this room"))
await p.type(q('textarea'), '@everyone all of you'); await p.key('Enter')
check('@everyone, allowed in this room only, reaches the others', await has(h, `[...document.querySelectorAll('.msg.forme')].some(m=>/all of you/.test(m.textContent))`))

// 4. Someone who only manages roles.
const make = async (name, ...perms) => { await s.mouse(btn('+ New role')); check(`a new role is shown as soon as it's made (${name})`, await has(s, `document.querySelector('.list button.sel')?.textContent==='New role'`) && await has(s, `document.querySelector('.edit input')?.value==='New role'`)); await s.run(`const i=document.querySelector('.edit input'); i.value=${JSON.stringify(name)}; i.dispatchEvent(new Event('input',{bubbles:true}))`); await toggle(...perms); await has(s, btn(name)) }
await make('Strong', 'Ban members'); await make('Rooms', 'Manage rooms'); await make('Plain', 'Add reactions'); await make('Givers', 'Manage roles')
const rolesOf = async (x, name) => { await x.run(`const e=[...document.querySelectorAll('.members .m')].find(m=>m.textContent.includes(${JSON.stringify(name)})); const r=e.getBoundingClientRect(); e.dispatchEvent(new MouseEvent('contextmenu',{bubbles:true,cancelable:true,clientX:r.x+10,clientY:r.y+8,view:window}))`); await has(x, q('.menu button')); await x.mouse(btn('Roles...', q('.menu'))); await has(x, q('.dialog .opt')) }
const opt = (name) => `[...document.querySelectorAll('.dialog .opt')].find(o=>o.textContent.includes(${JSON.stringify(name)}))`
await rolesOf(h, 'Player'); await h.mouse(opt('Givers') + `.querySelector('input')`); await h.mouse(btn('Save', q('.dialog')))
await until(async () => one('SELECT COUNT(*) n FROM member_roles').n === 1); await H.wait(300)
await rolesOf(p, 'Player')
const can = async (name) => p.run(`const o=${opt(name)}; return [!o.querySelector('input').disabled, o.title]`)
const strong = await can('Strong'), rooms = await can('Rooms'), plain = await can('Plain')
check("a role manager can't give what they don't have, or who may ban", !strong[0] && /administrators/.test(strong[1]) && !rooms[0] && /more than you may do/.test(rooms[1]), [strong, rooms]); await p.shot('roles-give')
check('and can give the rest', plain[0]); await p.mouse(opt('Plain') + `.querySelector('input')`); await p.mouse(btn('Save', q('.dialog')))
check('which the server takes', await until(async () => one('SELECT COUNT(*) n FROM member_roles').n === 2))
const ps = await settings(P, p); await ps.mouse(btn('Strong')); await has(ps, `document.querySelector('.edit input')?.value==='Strong'`)
check("nor delete such a role, or change who may ban", await ps.run(`return ${btn('Delete role')}.disabled && ${perm('Ban members')}.disabled && ${perm('Remove members')}.disabled`)); await ps.shot('roles-panel')
process.exit(bad ? 1 : 0)
