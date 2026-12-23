// What diagnostics may hold and where they go (src/lib/scrub.js, DESIGN.md
// 16.55). Instant; before every release.
import fs from 'node:fs'
const { scrub, about } = await import('data:text/javascript,' + encodeURIComponent(fs.readFileSync(new URL('./src/lib/scrub.js', import.meta.url), 'utf8')))
let bad = 0
const is = (got, want, what) => JSON.stringify(got) === JSON.stringify(want) || (bad++, console.error('WRONG:', what, JSON.stringify(got), 'instead of', JSON.stringify(want)))

// Addresses, wherever they are.
is(scrub('connected (srflx 203.0.113.7:50123 <-> host 192.168.1.20; again)'), 'connected (srflx (address):50123 <-> host (address); again)', 'IPv4')
is(scrub('at [2001:db8:1:2:3:4:5:6]:7300'), 'at [(address)]:7300', 'IPv6')
is(scrub('from 2001:db8::7, fe80::1 and ::1'), 'from (address), (address) and (address)', 'short IPv6')
is(scrub({ a: ['203.0.113.7'], n: 3, b: { c: 'x 10.0.0.1.' }, d: null }), { a: ['(address)'], n: 3, b: { c: 'x (address).' }, d: null }, 'inside')
// What only looks like one stays.
for (const s of ['2026/12/23 08:29:18 call:   3.4s', 'driver 595.112.07 (in use)', 'driver 32.0.15.6094', 'Eris 0.23.0 to 0.23.1-rc.2', '0x10de:0x2786', '1920x1080 at 60 fps, 7.7 Mbps', '08:29:18.598730 up']) is(scrub(s), s, 'left alone')
// Names in folders, and the VPN's.
is(scrub('C:\\Users\\Some One\\AppData\\x.dll and /home/someone/.config/Eris'), 'C:\\Users\\(user)\\AppData\\x.dll and /home/(user)/.config/Eris', 'folders')
is(scrub('network: Some VPN carries the traffic (wg0-some)', [['Some VPN', 'a VPN'], ['wg0-some', 'its adapter']]), 'network: a VPN carries the traffic (its adapter)', 'the VPN')
// Whose it is.
const all = ['a.example:7300', 'b.example:7300']
is(about('server b.example:7300: not reachable straight', all, 'a.example:7300'), 'b.example:7300', 'the one it names, even in a call')
is(about('voice: microphone on', all, 'a.example:7300'), 'a.example:7300', 'the call')
is(about('voice: microphone on', all, ''), '', 'no call: stays here')
is(about('server gone.example:7300: connection closed', all, 'a.example:7300'), '', 'one we left')
is(about('moving from a.example:7300 to b.example:7300', all, 'a.example:7300'), '', 'two of them')
is(about('server b.example:7300: not reachable straight, nor through the introducer a.example:7300 (no answer)', all, 'a.example:7300'), 'b.example:7300', 'not the introducer')
is(about('server gone.example:7300: not reachable straight, nor through the introducer a.example:7300 (no answer)', all, 'a.example:7300'), '', 'one we left, by way of another')
console.log(bad ? `== diagnostics: ${bad} wrong` : '== diagnostics: nothing in them that shouldn\'t be')
process.exit(bad ? 1 : 0)
