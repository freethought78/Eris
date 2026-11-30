// Colour palettes (Dev Notes #145): presets, and your own (kept on this PC).
// A palette is the app's colour settings (app.css :root); applied before the
// window first draws, and again whenever it changes.
const KEY = 'eris-palette'

export const COLORS = [
  ['bg', 'Background'],
  ['surface', 'Panels'],
  ['surface-2', 'Raised parts'],
  ['border', 'Lines'],
  ['text', 'Text'],
  ['muted', 'Quiet text'],
  ['accent', 'Buttons'],
  ['highlight', 'Highlight'],
  ['good', 'Good (online, speaking)'],
  ['warn', 'Warning'],
  ['focus', 'Focus'],
]

export const PRESETS = {
  classic: { name: 'Classic', bg: '#1a1a2e', surface: '#16213e', 'surface-2': '#1f2b4d', border: '#2a2a4a', text: '#e0e0e0', muted: '#9aa3b8', accent: '#0f3460', highlight: '#e94560', good: '#4ecca3', warn: '#f0a500', focus: '#5b7fe0' },
  slate: { name: 'Slate', bg: '#0d0f14', surface: '#13161d', 'surface-2': '#1b1f28', border: '#262b36', text: '#e3e6ec', muted: '#8a92a3', accent: '#232a38', highlight: '#e05561', good: '#43c59e', warn: '#e8a33d', focus: '#6c8cff' },
  light: { name: 'Light', bg: '#f4f5f7', surface: '#ffffff', 'surface-2': '#e9ecf1', border: '#d3d8e0', text: '#1d2330', muted: '#5f6b7d', accent: '#dfe5ee', highlight: '#d8334a', good: '#1f9d6e', warn: '#b7791f', focus: '#3b63d1' },
  midnight: { name: 'Midnight', bg: '#0b1020', surface: '#111a33', 'surface-2': '#182447', border: '#22305a', text: '#dbe4ff', muted: '#8b9bc7', accent: '#1d3a7a', highlight: '#5b9dff', good: '#3fd0a0', warn: '#f2b84b', focus: '#8fb8ff' },
  forest: { name: 'Forest', bg: '#0f1a14', surface: '#14231b', 'surface-2': '#1b3024', border: '#264133', text: '#e1efe6', muted: '#8fae9c', accent: '#1f4a33', highlight: '#e9a23b', good: '#5fd38d', warn: '#e9c23b', focus: '#7fd6a8' },
  plum: { name: 'Plum', bg: '#1a1222', surface: '#22172d', 'surface-2': '#2d1f3b', border: '#3b2a4d', text: '#ece2f5', muted: '#a993bd', accent: '#4a2a66', highlight: '#e75fa6', good: '#5ed1b0', warn: '#f0b04a', focus: '#b48cff' },
  ember: { name: 'Ember', bg: '#1c1412', surface: '#251a16', 'surface-2': '#31221c', border: '#43302a', text: '#f2e6df', muted: '#b39a8e', accent: '#5a2e1e', highlight: '#ff6b3d', good: '#6fcf97', warn: '#f2c94c', focus: '#ffa070' },
  nord: { name: 'Nord', bg: '#2e3440', surface: '#3b4252', 'surface-2': '#434c5e', border: '#4c566a', text: '#eceff4', muted: '#a3acbf', accent: '#5e81ac', highlight: '#bf616a', good: '#a3be8c', warn: '#ebcb8b', focus: '#88c0d0' },
  dracula: { name: 'Dracula', bg: '#282a36', surface: '#21222c', 'surface-2': '#343746', border: '#44475a', text: '#f8f8f2', muted: '#a4a8c5', accent: '#44475a', highlight: '#ff79c6', good: '#50fa7b', warn: '#f1fa8c', focus: '#bd93f9' },
  'solarized-dark': { name: 'Solarized Dark', bg: '#002b36', surface: '#073642', 'surface-2': '#0b4452', border: '#1c5563', text: '#eee8d5', muted: '#93a1a1', accent: '#145f73', highlight: '#dc322f', good: '#859900', warn: '#b58900', focus: '#268bd2' },
  'solarized-light': { name: 'Solarized Light', bg: '#fdf6e3', surface: '#eee8d5', 'surface-2': '#e4ddc8', border: '#d3cbb4', text: '#073642', muted: '#657b83', accent: '#e0d8c0', highlight: '#dc322f', good: '#859900', warn: '#b58900', focus: '#268bd2' },
  gruvbox: { name: 'Gruvbox', bg: '#282828', surface: '#32302f', 'surface-2': '#3c3836', border: '#504945', text: '#ebdbb2', muted: '#a89984', accent: '#504945', highlight: '#fb4934', good: '#b8bb26', warn: '#fabd2f', focus: '#83a598' },
}

// The palette in use: {preset, own} (own: your colours, when you made your own).
export function loadPalette() {
  try {
    return JSON.parse(localStorage.getItem(KEY)) || { preset: 'classic' }
  } catch {
    return { preset: 'classic' }
  }
}

export function colorsOf(p) {
  return { ...PRESETS.classic, ...(PRESETS[p?.preset] || {}), ...(p?.own || {}) }
}

export function applyPalette(p = loadPalette()) {
  const c = colorsOf(p)
  for (const [k] of COLORS) document.documentElement.style.setProperty('--' + k, c[k])
  // Light palettes: the browser's own parts (scroll bars, form controls) light too.
  const light = parseInt(c.bg.slice(1, 3), 16) + parseInt(c.bg.slice(3, 5), 16) + parseInt(c.bg.slice(5, 7), 16) > 384
  document.documentElement.style.colorScheme = light ? 'light' : 'dark'
}

export function savePalette(p) {
  try {
    localStorage.setItem(KEY, JSON.stringify(p))
  } catch {}
  applyPalette(p)
}
