// Going around a VPN (DESIGN.md 16.19): cameras and shares connect straight
// between PCs, and many VPNs let nothing in, so with one on they can't reach
// anyone. Most VPN apps can leave chosen apps outside the tunnel ("split
// tunnelling"); this finds whether a VPN carries this PC's traffic and which
// one it is, so the window can show that VPN's own steps, and does it in one
// click where the VPN offers a way to (Mullvad's command line). Whether it
// worked is checked by the window itself (netstate.svelte.js: the address
// Eris reaches the internet from, against this PC's home address), so a VPN
// whose menus changed shows up as "still through your VPN", not silence.
//
// Nothing here changes routes or fights a VPN: Eris only asks the VPN app.
const { execFile } = require('node:child_process')
const fs = require('node:fs')
const path = require('node:path')

// The VPNs Eris knows by name: what their programs and network adapters are
// called (any part of the name, any case). The steps for each are in the
// window (src/lib/vpnguide.js), by id.
const KNOWN = [
  { id: 'mullvad', name: 'Mullvad VPN', procs: ['mullvad'], adapters: [/mullvad/i] },
  { id: 'nordvpn', name: 'NordVPN', procs: ['nordvpn', 'nordlynx'], adapters: [/nord/i] },
  { id: 'expressvpn', name: 'ExpressVPN', procs: ['expressvpn'], adapters: [/expressvpn/i] },
  { id: 'proton', name: 'Proton VPN', procs: ['protonvpn', 'proton-vpn', 'proton vpn'], adapters: [/proton/i] },
  { id: 'surfshark', name: 'Surfshark', procs: ['surfshark'], adapters: [/surfshark/i] },
  { id: 'pia', name: 'Private Internet Access', procs: ['pia-daemon', 'pia-service', 'pia-client', 'private internet access'], adapters: [/^wgpia/i, /private internet access/i] },
  { id: 'cyberghost', name: 'CyberGhost', procs: ['cyberghost'], adapters: [/cyberghost/i] },
  { id: 'windscribe', name: 'Windscribe', procs: ['windscribe'], adapters: [/windscribe/i] },
  { id: 'ipvanish', name: 'IPVanish', procs: ['ipvanish'], adapters: [/ipvanish/i] },
  { id: 'norton', name: 'Norton VPN', procs: ['nortonvpn', 'norton vpn', 'nortonsecurevpn', 'norton secure vpn'], adapters: [/norton/i] },
  { id: 'hotspotshield', name: 'Hotspot Shield', procs: ['hotspotshield', 'hotspot shield', 'hsscp'], adapters: [/hotspot ?shield/i] },
  { id: 'tunnelbear', name: 'TunnelBear', procs: ['tunnelbear'], adapters: [/tunnelbear/i] },
  // Plain tunnels with no app of their own to leave Eris out.
  { id: 'wireguard', name: 'WireGuard', procs: ['wireguard'], adapters: [/^wg\d/i, /wireguard/i] },
  { id: 'openvpn', name: 'OpenVPN', procs: ['openvpn'], adapters: [/^tun\d/i, /tap-windows/i, /openvpn/i] },
]

function run(cmd, args, timeout = 6000) {
  return new Promise((resolve) => {
    execFile(cmd, args, { timeout, windowsHide: true, maxBuffer: 4 << 20 }, (err, stdout) => resolve(err ? '' : String(stdout)))
  })
}

// route: the network the PC sends to the internet through, and whether it's
// a real network card (a VPN's adapter is virtual). Asked for one internet
// address (nothing is sent).
async function route() {
  if (process.platform === 'linux') {
    const out = await run('ip', ['-4', 'route', 'get', '1.1.1.1'])
    const dev = /\bdev\s+(\S+)/.exec(out)?.[1] || ''
    if (!dev) return null
    // Real network cards have a device behind them; tunnels don't.
    return { adapter: dev, description: dev, virtual: !fs.existsSync(`/sys/class/net/${dev}/device`) }
  }
  if (process.platform === 'darwin') {
    const out = await run('route', ['-n', 'get', '1.1.1.1'])
    const dev = /interface:\s*(\S+)/.exec(out)?.[1] || ''
    if (!dev) return null
    return { adapter: dev, description: dev, virtual: /^(utun|ipsec|ppp|tun|tap|wg)/i.test(dev) }
  }
  if (process.platform === 'win32') {
    const ps =
      "$r = Find-NetRoute -RemoteIPAddress 1.1.1.1 -ErrorAction SilentlyContinue | Where-Object { $_.InterfaceIndex } | Select-Object -First 1;" +
      'if ($r) { $a = Get-NetAdapter -InterfaceIndex $r.InterfaceIndex -IncludeHidden -ErrorAction SilentlyContinue;' +
      ' "$($a.Name)`t$($a.InterfaceDescription)`t$($a.HardwareInterface)" }'
    const out = (await run('powershell.exe', ['-NoProfile', '-NonInteractive', '-Command', ps], 10000)).trim()
    if (!out) return null
    const [adapter, description, hw] = out.split('\t')
    return { adapter, description, virtual: hw !== 'True' }
  }
  return null
}

async function processes() {
  if (process.platform === 'linux') {
    const names = []
    for (const p of fs.readdirSync('/proc')) {
      if (!/^\d+$/.test(p)) continue
      try {
        names.push(fs.readFileSync(`/proc/${p}/comm`, 'utf8').trim())
      } catch {}
    }
    return names
  }
  if (process.platform === 'darwin') return (await run('ps', ['-axco', 'comm'])).split('\n').map((s) => s.trim())
  if (process.platform === 'win32') return (await run('tasklist', ['/fo', 'csv', '/nh'], 10000)).split('\n').map((l) => (/^"([^"]+)"/.exec(l)?.[1] || ''))
  return []
}

// The programs to leave outside the VPN: the app, and its helpers (shares go
// out from the share helper, Play Together's player from its own). macOS
// VPNs take the .app bundle. A Linux AppImage's own path (not the folder it
// unpacks to, which changes every time).
function exePaths(helperExe) {
  if (process.platform === 'darwin') {
    const m = /^(.*?\.app)\//.exec(process.execPath)
    return [m ? m[1] : process.execPath]
  }
  const app = process.env.APPIMAGE || process.execPath
  const list = [app]
  if (!process.env.APPIMAGE) for (const h of ['ptsend', 'ptrecv']) if (fs.existsSync(helperExe(h))) list.push(helperExe(h))
  return list
}

function mullvadCli() {
  const tries = {
    linux: ['/usr/bin/mullvad', '/usr/local/bin/mullvad'],
    darwin: ['/usr/local/bin/mullvad', '/Applications/Mullvad VPN.app/Contents/Resources/mullvad'],
    win32: [path.join(process.env.ProgramFiles || 'C:\\Program Files', 'Mullvad VPN', 'resources', 'mullvad.exe')],
  }[process.platform] || []
  return tries.find((p) => fs.existsSync(p)) || ''
}

const mullvadExclude = () => ['/usr/bin/mullvad-exclude', '/usr/local/bin/mullvad-exclude'].find((p) => fs.existsSync(p)) || ''

// status: whether a VPN carries this PC's traffic, which one, and what Eris
// can do about it here.
async function status(helperExe) {
  const r = await route()
  const procs = (await processes()).map((p) => p.toLowerCase())
  // The adapter carrying the traffic names the VPN best; a plain tunnel
  // (tun0, wg0) is named by the VPN app running instead, if there is one.
  const generic = (k) => k.id === 'wireguard' || k.id === 'openvpn'
  const byAdapter = r?.virtual ? KNOWN.find((k) => k.adapters.some((re) => re.test(r.adapter) || re.test(r.description))) : null
  const running = KNOWN.filter((k) => k.procs.some((n) => procs.some((p) => p.includes(n))))
  const vpn = (byAdapter && !generic(byAdapter) ? byAdapter : null) || running.find((k) => !generic(k)) || byAdapter || running[0] || null
  const out = {
    active: !!r?.virtual,
    adapter: r ? `${r.adapter}${r.description && r.description !== r.adapter ? ` (${r.description})` : ''}` : '',
    id: vpn?.id || (r?.virtual ? 'unknown' : ''),
    name: vpn?.name || (r?.virtual ? 'a VPN' : ''),
    platform: process.platform,
    paths: exePaths(helperExe),
    oneClick: false,
    excluded: false,
  }
  if (vpn?.id === 'mullvad') {
    const cli = mullvadCli()
    out.oneClick = process.platform === 'linux' ? !!mullvadExclude() && !!cli : !!cli
    // On Linux, an excluded program is in Mullvad's own control group.
    if (process.platform === 'linux') {
      try {
        out.excluded = fs.readFileSync('/proc/self/cgroup', 'utf8').includes('mullvad-exclusions')
      } catch {}
    }
  }
  return out
}

// mullvad: leave Eris outside Mullvad's tunnel. Linux: Eris starts again
// through mullvad-exclude (and does at every start while this is on: see
// main.js). Windows and macOS: Eris's programs go on Mullvad's split
// tunnelling list (kept by Mullvad), then Eris starts again so every
// connection is made afresh.
async function mullvadOn(helperExe) {
  const cli = mullvadCli()
  if (!cli) return { ok: false, error: "Mullvad's command line wasn't found" }
  if (process.platform === 'linux') return mullvadExclude() ? { ok: true, relaunch: 'exclude' } : { ok: false, error: 'mullvad-exclude wasn\'t found' }
  for (const p of exePaths(helperExe)) {
    const r = await new Promise((resolve) => execFile(cli, ['split-tunnel', 'app', 'add', p], { windowsHide: true, timeout: 8000 }, (err, so, se) => resolve(err ? String(se || err.message) : '')))
    if (r) return { ok: false, error: r.trim().slice(0, 300) }
  }
  await run(cli, ['split-tunnel', 'set', 'on'])
  return { ok: true, relaunch: 'plain' }
}

module.exports = { status, mullvadOn, mullvadExclude, mullvadCli, run }
