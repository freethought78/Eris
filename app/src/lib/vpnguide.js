// How to leave Eris outside each VPN (DESIGN.md 16.19), from each VPN's own
// help pages, December 2026. Not tried with each VPN: menus change, so the
// window never trusts these steps alone; it checks the result (netstate).
// support: 'yes', 'beta' (the VPN calls it a test version), 'no' (that VPN
// can't leave one app out on this system).
// The name the feature goes by in each app is in its steps.

const NO_APP = (name) => `${name} can't leave one app outside its tunnel on this system.`

export const GUIDE = {
  mullvad: {
    all: { support: 'yes', steps: 'Eris can do this for you (below). By hand: Mullvad VPN → Settings → Split tunneling → turn it on → add Eris (on Linux, start Eris with mullvad-exclude in front).' },
  },
  nordvpn: {
    win32: { support: 'yes', steps: 'NordVPN → Settings → Split tunneling → turn it on → Add apps (or Browse apps) → choose Eris and its helper programs (paths below). The list shows only apps that are open: keep Eris open, or use Browse apps.' },
    darwin: { support: 'no', steps: NO_APP('NordVPN on a Mac') },
    linux: { support: 'no', steps: `${NO_APP('NordVPN on Linux')} (Its Allowlist is by port or network, which doesn't fit connections to many different PCs.)` },
  },
  expressvpn: {
    all: { support: 'yes', steps: 'ExpressVPN → Settings (Options) → Split tunneling → manage connections per app → set Eris to Bypass VPN (older versions: "Do not allow selected apps to use the VPN", then add Eris). On a Mac, allow ExpressVPN\'s system extension when macOS asks.' },
  },
  proton: {
    win32: { support: 'yes', steps: 'Proton VPN → Settings → Split tunneling → turn it on → Exclude mode → add Eris and its helper programs. (Needs a paid plan.)' },
    darwin: { support: 'beta', steps: 'Proton VPN → Settings → Connection → Split tunneling → turn it on → excluded apps → add Eris. (Proton calls it experimental on Macs; needs a paid plan.)' },
    linux: { support: 'beta', steps: 'Proton VPN (the official Ubuntu or Fedora app, not the Flatpak) → Settings → Features → Split tunneling → exclude Eris. Proton says to pick it again each time you connect. (A test version; needs a paid plan.)' },
  },
  surfshark: {
    win32: { support: 'yes', steps: 'Surfshark → Settings → VPN settings → Bypasser → turn it on → Bypass VPN → Apps → add Eris and its helper programs.' },
    darwin: { support: 'yes', steps: 'Surfshark → Settings → VPN settings → Bypasser → turn it on → add Eris. (macOS 12 or newer.)' },
    linux: { support: 'no', steps: NO_APP('Surfshark on Linux') },
  },
  pia: {
    win32: { support: 'yes', steps: 'Private Internet Access → Settings → Split Tunnel → turn it on → Add Application → choose Eris (and its helper programs) → set each to Bypass VPN.' },
    darwin: { support: 'yes', steps: 'Private Internet Access → Settings → Split Tunnel → turn it on → Add Application → Eris → Bypass VPN. (Some macOS versions lacked it: if it isn\'t there, update PIA.)' },
    linux: { support: 'yes', steps: 'Private Internet Access → Settings → Split Tunnel → turn it on → Add Application → Eris → Bypass VPN. PIA leaves out the program file itself, so an AppImage may need adding again after Eris updates.' },
  },
  cyberghost: {
    all: { support: 'no', steps: `${NO_APP('CyberGhost on a computer')} (Its exceptions are for websites only.)` },
  },
  windscribe: {
    win32: { support: 'yes', steps: 'Windscribe → Preferences → Split Tunneling → turn it on → Mode: Exclusive → Apps → add Eris and its helper programs.' },
    darwin: { support: 'beta', steps: 'Windscribe → Preferences → Split Tunneling → allow its system extension → Mode: Exclusive → Apps → add Eris. (Some versions only offer addresses on a Mac.)' },
    linux: { support: 'yes', steps: 'Windscribe → Preferences → Split Tunneling → turn it on → Mode: Exclusive → Apps → add Eris.' },
  },
  ipvanish: {
    win32: { support: 'yes', steps: 'IPVanish → Settings → Split Tunneling → turn it on → add Eris and its helper programs to bypass the VPN.' },
    darwin: { support: 'yes', steps: 'IPVanish → Settings → Split Tunneling → turn it on → add Eris.' },
    linux: { support: 'no', steps: NO_APP('IPVanish on Linux') },
  },
  norton: {
    win32: { support: 'yes', steps: 'Norton VPN → Settings (or VPN Preferences) → turn on Split Tunneling → Manage Apps → Add Application → Eris and its helper programs; then turn the VPN off and on.' },
    darwin: { support: 'yes', steps: 'Norton VPN → Settings → VPN Preferences (or Connection Settings) → turn on Split Tunneling → Manage Apps → Add Application → Eris; then turn the VPN off and on.' },
    linux: { support: 'no', steps: NO_APP('Norton VPN on Linux') },
  },
  hotspotshield: {
    win32: { support: 'yes', steps: 'Hotspot Shield → Settings → Split tunneling (Smart VPN) → choose apps that bypass the VPN → add Eris and its helper programs.' },
    darwin: { support: 'beta', steps: 'Hotspot Shield → Settings → look for Split tunneling or Smart VPN and add Eris to the apps that bypass the VPN (not every Mac version has it).' },
    linux: { support: 'no', steps: NO_APP('Hotspot Shield on Linux') },
  },
  tunnelbear: {
    win32: { support: 'yes', steps: 'TunnelBear → Settings → SplitBear → turn it on → Add applications → Eris and its helper programs. (SplitBear needs a paid plan.)' },
    darwin: { support: 'no', steps: `${NO_APP('TunnelBear on a Mac')} (SplitBear there is for websites only.)` },
    linux: { support: 'no', steps: NO_APP('TunnelBear on Linux') },
  },
  wireguard: {
    all: { support: 'no', steps: "Plain WireGuard has no way to leave one app out (its AllowedIPs are by address). Your VPN provider's own app may: try that instead, or switch the tunnel off while you share." },
  },
  openvpn: {
    all: { support: 'no', steps: "Plain OpenVPN has no way to leave one app out. Your VPN provider's own app may: try that instead, or switch the VPN off while you share." },
  },
  unknown: {
    all: { support: 'yes', steps: 'Look in your VPN app\'s settings for split tunnelling (also called Bypasser, SplitBear, Smart VPN or app exclusions) and add Eris, and its helper programs, to the apps that bypass the VPN. Then check below.' },
  },
}

export function guideFor(id, platform) {
  const g = GUIDE[id] || GUIDE.unknown
  return g[platform] || g.all || GUIDE.unknown.all
}
