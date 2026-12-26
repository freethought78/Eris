// The clicking for test-windows.sh (tools/cdp.mjs).
import { cdp, until, q, btn } from './tools/cdp.mjs'
const [port, out] = process.argv.slice(2)
const { list, page, wait } = cdp(port, out)
let bad = 0
setTimeout(() => (console.log('WRONG: it took over a minute'), process.exit(1)), 60000)
const check = (what, ok, more = '') => (console.log(`${ok ? 'ok   ' : 'WRONG'} ${what}${more !== '' ? ` (${more})` : ''}`), ok || bad++)
const main = await page((await list()).find((t) => t.url.startsWith('file:')))
// 1. Full screen, and out of the stream.
await until(() => main.run(`return !!document.querySelector('.mtile.share video')?.videoWidth`), 20000)
await main.run(`document.querySelector('.mtile.share button[title^=Fullscreen]').click()`)
check('the stream fills the screen', await until(() => main.run(`return document.fullscreenElement?.matches('.mtile.share')`)))
await wait(500)
await main.run(`${btn('Stop watching')}.click()`)
const t0 = Date.now()
const left = await until(() => main.run(`return !document.fullscreenElement`), 4000)
check('leaving the stream leaves full screen', left, left ? `${Date.now() - t0} ms` : 'still full screen')
if (!left) await main.run(`document.exitFullscreen()`)
if (process.env.ONLY_FULL) process.exit(bad ? 1 : 0)

// 2. Settings.
const gear = `document.querySelector('button[title^="Settings:"]')`
await main.mouse(gear)
const find = async () => (await list()).find((t) => t.url === 'about:blank' || /Settings/.test(t.title))
if (!(await until(find))) {
  console.log('no Settings window:', JSON.stringify((await list()).map((t) => [t.type, t.url, t.title])), await main.run(`return [...document.querySelectorAll('button')].filter(b=>/etting/.test(b.title)).map(b=>b.title+' '+JSON.stringify(b.getBoundingClientRect())).join('; ')+' over: '+!!document.querySelector('.settings')`))
  process.exit(1)
}
let s = await page(await find())
check('Settings has a window of its own, with its sections', await until(() => s.run(`return document.querySelectorAll('nav button').length > 6`)), await s.run(`return document.title + ': ' + [...document.querySelectorAll('nav button')].map(b=>b.textContent).join(', ')`))
check('Eris itself still shows the chat', await main.run(`return !document.querySelector('.settings') && !!document.querySelector('.chat')`))
await wait(400); await s.shot('settings'); await main.shot('eris-behind')
check('its style is there', await s.run(`return getComputedStyle(document.querySelector('nav')).width === '240px'`))
await s.mouse(btn('Appearance')); await until(() => s.run(`return !!document.querySelector('.presets')`))
await s.mouse(btn('Light', q('.presets')))
check('a palette chosen there colours both', await until(async () => (await s.run(`return getComputedStyle(document.body).backgroundColor`)) === 'rgb(244, 245, 247)' && (await main.run(`return getComputedStyle(document.body).backgroundColor`)) === 'rgb(244, 245, 247)'))
await s.shot('light'); await s.mouse(btn('Classic', q('.presets')))
const pttBtn = `[...document.querySelectorAll('.devices label.choice')].find(b=>/^\\s*push to talk/i.test(b.textContent))`
const keyBtn = `[...document.querySelectorAll('button')].find(b=>/backquote|press a key|choose a key|change|set a key/i.test(b.textContent))`
// The push-to-talk key is caught in this window.
await s.mouse(btn('Voice & video'))
await until(() => s.run(`return !!document.querySelector('.devices')`))
if (!(await until(() => s.run(`return !!${pttBtn}`)))) console.log('labels:', await s.run(`return [...document.querySelectorAll('.devices label')].map(b=>JSON.stringify(b.textContent.trim().slice(0,40))).join(' ')`))
await s.mouse(pttBtn)
await until(() => s.run(`return !!${keyBtn}`), 3000); await s.shot('voice')
if (await s.run(`return !!${keyBtn}`)) {
  await s.mouse(keyBtn); await wait(150); await s.key('g', 'KeyG')
  check('the push-to-talk key is taken there', await until(() => s.run(`return [...document.querySelectorAll('button,b')].some(b=>b.textContent.trim()==='G')`), 3000))
} else check('the push-to-talk key button is there', false)
// A module put on in Settings shows at once in the server's state here.
const yours = s
await main.mouse(q('.srvgear'))
const second = async () => (await list()).find((t) => /: settings - Eris/.test(t.title))
s = await page(await until(second))
check("the server's settings have a window of their own beside yours", (await list()).length === 3, (await list()).map((t) => t.title).join(' | '))
const both = [await yours.run(`return [...document.querySelectorAll('nav button')].map(b=>b.textContent)`), await until(async () => { const l = await s.run(`return [...document.querySelectorAll('nav button')].map(b=>b.textContent)`); return l.length && l })]
check('with nothing in both', !both[0].some((x) => both[1].includes(x)), both.map((l) => l.join(', ')).join(' || '))
await s.mouse(btn('The server')); await until(() => s.run(`return !!document.querySelector('.module input')`))
await s.mouse(q('.module input'))
check('a switch there works (the table: Chips appears)', await until(() => s.run(`return !!${btn('Chips')}`)))
await s.shot('server')
// Copying works from there.
const copyBtn = btn('Copy')
if (await s.run(`return !!${copyBtn}`)) { await s.send('Page.bringToFront'); await s.mouse(copyBtn); await wait(400); check('Copy works there', !(await s.run(`return /couldn|failed/i.test(document.body.innerText)`))) }
// What the panels ask, they ask in this window: a file, a name, the right-click menu, yes or no.
await s.send('Page.enable'); await s.send('Page.setInterceptFileChooserDialog', { enabled: true })
await s.mouse(btn('Roles')); await until(() => s.run(`return !!document.querySelector('.list button')`))
await s.mouse(btn('+ New role')) // (a new server has only everyone's, which has no icon)
await until(() => s.run(`const l=[...document.querySelectorAll('.list button:not(.new)')].filter(b=>b.textContent!=='everyone'); l[0]?.click(); return !!l[0]`))
await until(() => s.run(`return !!${btn('Pick...')}`))
await s.mouse(btn('Pick...'))
check('the emoji picker opens there', await until(() => s.run(`return !!document.querySelector('.picker')`)))
await until(() => s.run(`return document.querySelectorAll('.picker .tabs button').length > 5`)); await s.shot('roles')
await s.mouse(q('.picker .tabs button')); await until(() => s.run(`return !!document.querySelector('.picker .add')`)); await s.mouse(btn('+ Add', q('.picker')))
const chooser = await s.event('Page.fileChooserOpened')
check('it can choose a file', chooser)
if (chooser) await s.send('DOM.setFileInputFiles', { files: [new URL('build/icon.png', import.meta.url).pathname], backendNodeId: chooser.backendNodeId })
check('it asks the name there, not in Eris', (await until(() => s.run(`return !!document.querySelector('form.box input')`))) && !(await main.run(`return !!document.querySelector('form.box input')`)))
await s.shot('ask')
await s.mouse(btn('OK', q('form.box'))); const own = `document.querySelector('.picker .grid button img')`
check('the emoji is added', await until(() => s.run(`return !!${own}`)))
await s.mouse(own, 'right')
check('its right-click menu is there, not in Eris', (await until(() => s.run(`return !!document.querySelector('.menu button')`))) && !(await main.run(`return !!document.querySelector('.menu')`)))
s.mouse(btn('Remove', q('.menu')))
const question = await s.event('Page.javascriptDialogOpening')
check('yes or no is asked there', question, question?.message)
await s.send('Page.handleJavaScriptDialog', { accept: true })
check('and the answer is followed', await until(() => s.run(`return !${own}`)))
await s.key('Escape'); check('Esc closes the picker alone', (await until(() => s.run(`return !document.querySelector('.picker')`))) && (await list()).length === 3)
await s.key('Escape'); check('and then that window, not yours', await until(async () => (await list()).length === 2 && !(await second())))
s = yours
await s.mouse(btn('Your stream')); await wait(200); await s.shot('stream')
// Bigger, for next time; the gear brings the same one forward.
await s.run(`window.resizeTo(1111, 640)`); await wait(800)
await main.mouse(gear); await wait(500)
check('the gear again: still one window, where it was', (await list()).length === 2 && (await s.run(`return document.querySelector('nav button.sel').textContent`)) === 'Your stream')
await s.key('Escape'); check('Esc closes it', await until(async () => (await list()).length === 1))
await main.mouse(gear)
const again = await page(await until(find))
check('it opens as big as it was left', await until(() => again.run(`return Math.abs(outerWidth-1111)<4 && Math.abs(outerHeight-640)<40`)), await again.run(`return outerWidth+'x'+outerHeight`))
await again.run(`window.close()`).catch(() => {})
await until(async () => (await list()).length === 1)
await main.mouse(gear)
check('closed by its own button, it opens again', await until(async () => (await find()) && (await page(await find())).run(`return document.querySelectorAll('nav button').length > 6`)))
main.run(`window.close()`).catch(() => {})
const ended = async () => fetch(`http://127.0.0.1:${port}/json`).then(() => false, () => true)
check('closing Eris closes Settings too, and Eris ends', await until(ended))
process.exit(bad ? 1 : 0)
