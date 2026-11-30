// The built-in cards' pictures, drawn by Eris itself (no picture files, so
// nothing to license and nothing to break): a standard deck, its jokers and
// its back. A card is named like "std:AS" (ace of spades), "std:10H",
// "std:JK1", "std:back:1". Pictures are drawn once and kept.

export const CARD_W = 200
export const CARD_H = 280

const SUITS = { S: ['♠', '#16181d'], C: ['♣', '#16181d'], H: ['♥', '#c62828'], D: ['♦', '#c62828'] }
const cache = new Map()

function rounded(g, w, h, r) {
  g.beginPath()
  g.moveTo(r, 0)
  g.arcTo(w, 0, w, h, r)
  g.arcTo(w, h, 0, h, r)
  g.arcTo(0, h, 0, 0, r)
  g.arcTo(0, 0, w, 0, r)
  g.closePath()
}

function face(g, key) {
  rounded(g, CARD_W, CARD_H, 14)
  g.fillStyle = '#fbfaf6'
  g.fill()
  g.strokeStyle = '#b9b4a8'
  g.lineWidth = 3
  g.stroke()
  if (key.startsWith('JK')) {
    const red = key === 'JK1'
    g.fillStyle = red ? '#c62828' : '#16181d'
    g.font = 'bold 34px sans-serif'
    g.textAlign = 'center'
    g.textBaseline = 'middle'
    for (const [i, ch] of [...'JOKER'].entries()) g.fillText(ch, 26, 40 + i * 34)
    g.font = '120px serif'
    g.fillText('★', CARD_W / 2 + 14, CARD_H / 2)
    return
  }
  const suit = key.slice(-1)
  const rank = key.slice(0, -1)
  const [glyph, color] = SUITS[suit] || ['?', '#000']
  g.fillStyle = color
  g.textAlign = 'center'
  g.textBaseline = 'middle'
  const corner = () => {
    g.font = `bold ${rank === '10' ? 34 : 40}px sans-serif`
    g.fillText(rank, 28, 34)
    g.font = '34px serif'
    g.fillText(glyph, 28, 72)
  }
  corner()
  g.save()
  g.translate(CARD_W, CARD_H)
  g.rotate(Math.PI)
  corner()
  g.restore()
  if (['J', 'Q', 'K'].includes(rank)) {
    g.strokeStyle = color
    g.lineWidth = 3
    g.strokeRect(52, 52, CARD_W - 104, CARD_H - 104)
    g.font = 'bold 96px serif'
    g.fillText(rank, CARD_W / 2, CARD_H / 2 - 14)
    g.font = '60px serif'
    g.fillText(glyph, CARD_W / 2, CARD_H / 2 + 62)
  } else {
    g.font = rank === 'A' ? '150px serif' : '110px serif'
    g.fillText(glyph, CARD_W / 2, CARD_H / 2 + 6)
  }
}

const BACKS = { 1: '#23468f', blue: '#23468f', red: '#a3262b', green: '#1f6b3a', purple: '#5b2a86', black: '#222428' }

function back(g, color = '#23468f') {
  rounded(g, CARD_W, CARD_H, 14)
  g.fillStyle = '#fbfaf6'
  g.fill()
  g.save()
  g.beginPath()
  g.rect(12, 12, CARD_W - 24, CARD_H - 24)
  g.clip()
  g.fillStyle = color
  g.fillRect(0, 0, CARD_W, CARD_H)
  g.strokeStyle = 'rgba(255,255,255,0.28)'
  g.lineWidth = 2
  for (let i = -CARD_H; i < CARD_W + CARD_H; i += 16) {
    g.beginPath()
    g.moveTo(i, 0)
    g.lineTo(i + CARD_H, CARD_H)
    g.moveTo(i, CARD_H)
    g.lineTo(i + CARD_H, 0)
    g.stroke()
  }
  g.restore()
  g.strokeStyle = '#b9b4a8'
  g.lineWidth = 3
  rounded(g, CARD_W, CARD_H, 14)
  g.stroke()
}

// A card with words on it (a game pack's "text:..." cards), wrapped and
// made smaller until they fit.
function words(g, text) {
  rounded(g, CARD_W, CARD_H, 14)
  g.fillStyle = '#fbfaf6'
  g.fill()
  g.strokeStyle = '#b9b4a8'
  g.lineWidth = 3
  g.stroke()
  g.fillStyle = '#222'
  g.textAlign = 'center'
  g.textBaseline = 'middle'
  for (let size = 30; size >= 12; size -= 2) {
    g.font = `${size}px sans-serif`
    const lines = []
    let line = ''
    for (const w of text.split(/\s+/)) {
      const next = line ? line + ' ' + w : w
      if (g.measureText(next).width > CARD_W - 30 && line) {
        lines.push(line)
        line = w
      } else line = next
    }
    if (line) lines.push(line)
    const h = lines.length * size * 1.2
    if ((h <= CARD_H - 30 && lines.every((l) => g.measureText(l).width <= CARD_W - 20)) || size === 12) {
      lines.forEach((l, i) => g.fillText(l, CARD_W / 2, CARD_H / 2 - h / 2 + size * 0.6 + i * size * 1.2, CARD_W - 20))
      return
    }
  }
}

// A domino ("3-5"; "back"): two squares of pips, top and bottom.
function domino(g, k) {
  rounded(g, CARD_W, CARD_H, 18)
  g.fillStyle = k === 'back' ? '#1b1b1b' : '#fbfaf6'
  g.fill()
  g.strokeStyle = '#9e9e9e'
  g.lineWidth = 4
  g.stroke()
  if (k === 'back') return
  const [a, b] = k.split('-').map(Number)
  g.strokeStyle = '#555'
  g.lineWidth = 3
  g.beginPath()
  g.moveTo(24, CARD_H / 2)
  g.lineTo(CARD_W - 24, CARD_H / 2)
  g.stroke()
  const spots = {
    0: [], 1: [[1, 1]], 2: [[0, 0], [2, 2]], 3: [[0, 0], [1, 1], [2, 2]], 4: [[0, 0], [2, 0], [0, 2], [2, 2]],
    5: [[0, 0], [2, 0], [1, 1], [0, 2], [2, 2]], 6: [[0, 0], [2, 0], [0, 1], [2, 1], [0, 2], [2, 2]],
    7: [[0, 0], [2, 0], [0, 1], [1, 1], [2, 1], [0, 2], [2, 2]], 8: [[0, 0], [1, 0], [2, 0], [0, 1], [2, 1], [0, 2], [1, 2], [2, 2]],
    9: [[0, 0], [1, 0], [2, 0], [0, 1], [1, 1], [2, 1], [0, 2], [1, 2], [2, 2]],
  }
  const half = (n, y0) => {
    g.fillStyle = '#1b1b1b'
    for (const [c, r] of spots[n] || []) {
      g.beginPath()
      g.arc(50 + c * 50, y0 + 26 + r * 44, 13, 0, Math.PI * 2)
      g.fill()
    }
  }
  half(a, 0)
  half(b, CARD_H / 2)
}

// A Mahjong tile ("m3": characters 3, "s5": bamboo 5, "p9": circles 9,
// "wE": east wind, "dR": red dragon, "f1": a flower, "t2": a season; "back").
const NUM = ['', '一', '二', '三', '四', '五', '六', '七', '八', '九']
function mahjong(g, k) {
  rounded(g, CARD_W, CARD_H, 16)
  g.fillStyle = k === 'back' ? '#2e7d4f' : '#fbf8ef'
  g.fill()
  g.strokeStyle = k === 'back' ? '#1b4d30' : '#c9bf9f'
  g.lineWidth = 6
  g.stroke()
  if (k === 'back') return
  const suit = k[0]
  const n = Number(k.slice(1))
  g.textAlign = 'center'
  g.textBaseline = 'middle'
  const write = (text, size, color, y = CARD_H / 2) => {
    g.fillStyle = color
    g.font = `bold ${size}px serif`
    g.fillText(text, CARD_W / 2, y)
  }
  if (suit === 'm') {
    write(NUM[n], 78, '#1b1b1b', 92)
    write('萬', 88, '#c62828', 196)
  } else if (suit === 's') {
    // Bamboo: n sticks (the 1 is often a bird; a single tall stick here).
    g.fillStyle = '#2e7d32'
    const cols = n <= 3 ? n : n <= 6 ? 3 : 3
    const rows = Math.ceil(n / cols)
    for (let i = 0; i < n; i++) {
      const c = i % cols
      const r = Math.floor(i / cols)
      const x = CARD_W / 2 + (c - (Math.min(cols, n - r * cols) - 1) / 2) * 46
      const y = 40 + r * (200 / rows)
      g.fillRect(x - 9, y, 18, 200 / rows - 14)
    }
  } else if (suit === 'p') {
    const pos = { 1: [[1, 1]], 2: [[1, 0], [1, 2]], 3: [[0, 0], [1, 1], [2, 2]], 4: [[0, 0], [2, 0], [0, 2], [2, 2]], 5: [[0, 0], [2, 0], [1, 1], [0, 2], [2, 2]],
      6: [[0, 0], [2, 0], [0, 1], [2, 1], [0, 2], [2, 2]], 7: [[0, 0], [1, 0.5], [2, 1], [0, 1.5], [2, 1.5], [0, 2.3], [2, 2.3]],
      8: [[0, 0], [2, 0], [0, 0.75], [2, 0.75], [0, 1.5], [2, 1.5], [0, 2.25], [2, 2.25]], 9: [[0, 0], [1, 0], [2, 0], [0, 1], [1, 1], [2, 1], [0, 2], [1, 2], [2, 2]] }[n] || []
    for (const [c, r] of pos) {
      const x = 46 + c * 54
      const y = 52 + r * 88
      g.beginPath()
      g.arc(x, y, n === 1 ? 60 : 22, 0, Math.PI * 2)
      g.fillStyle = (c + r) % 2 ? '#1565c0' : '#c62828'
      g.fill()
      g.beginPath()
      g.arc(x, y, n === 1 ? 30 : 10, 0, Math.PI * 2)
      g.fillStyle = '#fbf8ef'
      g.fill()
    }
  } else if (suit === 'w') {
    write({ E: '東', S: '南', W: '西', N: '北' }[k[1]] || '?', 120, '#1b1b1b')
  } else if (suit === 'd') {
    if (k[1] === 'W') {
      g.strokeStyle = '#1565c0'
      g.lineWidth = 8
      g.strokeRect(40, 50, CARD_W - 80, CARD_H - 100)
    } else write(k[1] === 'R' ? '中' : '發', 120, k[1] === 'R' ? '#c62828' : '#2e7d32')
  } else if (suit === 'f' || suit === 't') {
    write((suit === 'f' ? ['梅', '蘭', '菊', '竹'] : ['春', '夏', '秋', '冬'])[n - 1] || '?', 100, suit === 'f' ? '#ad1457' : '#1565c0')
    write(String(n), 36, '#555', 240)
  }
}

// A game pack's own picture ("img:<hash>", from the server): a plain card
// until it has loaded, then the picture (onPictureLoaded tells the table).
let picBase = ''
const loaded = []
export function setPictureBase(base) {
  picBase = base
}
export function onPictureLoaded(fn) {
  loaded.push(fn)
  return () => loaded.splice(loaded.indexOf(fn), 1)
}
export const pictureUrl = (key) => picBase + key.slice(4)
function picture(g, key) {
  rounded(g, CARD_W, CARD_H, 14)
  g.fillStyle = '#e8e4da'
  g.fill()
  if (!picBase) return
  const im = new Image()
  im.crossOrigin = 'anonymous'
  im.onload = () => {
    g.clearRect(0, 0, CARD_W, CARD_H)
    g.save()
    rounded(g, CARD_W, CARD_H, 14)
    g.clip()
    const f = Math.max(CARD_W / im.width, CARD_H / im.height)
    g.drawImage(im, (CARD_W - im.width * f) / 2, (CARD_H - im.height * f) / 2, im.width * f, im.height * f)
    g.restore()
    urls.delete(key)
    for (const fn of loaded) fn(key)
  }
  im.src = pictureUrl(key)
}

// A piecepack tile ("S3": Suns 3, "M0": Moons null, "A1": Arms ace; "back").
const PP = { S: ['☀', '#c62828'], M: ['☾', '#212121'], C: ['♛', '#2e7d32'], A: ['⚜', '#1565c0'] }
export const PP_VALUES = ['·', 'A', '2', '3', '4', '5']
function piecepackTile(g, k) {
  rounded(g, CARD_W, CARD_H, 10)
  g.fillStyle = '#f3e9d2'
  g.fill()
  g.strokeStyle = '#8d6e46'
  g.lineWidth = 4
  g.stroke()
  if (k === 'back') {
    g.strokeStyle = '#8d6e46'
    g.lineWidth = 3
    g.beginPath()
    g.moveTo(CARD_W / 2, 10)
    g.lineTo(CARD_W / 2, CARD_H - 10)
    g.moveTo(10, CARD_H / 2)
    g.lineTo(CARD_W - 10, CARD_H / 2)
    g.stroke()
    return
  }
  const [glyph, color] = PP[k[0]] || ['?', '#000']
  const v = PP_VALUES[Number(k.slice(1))] ?? '?'
  g.fillStyle = color
  g.textAlign = 'center'
  g.textBaseline = 'middle'
  g.font = 'bold 110px serif'
  g.fillText(v, CARD_W / 2, CARD_H / 2 + 10)
  g.font = '44px serif'
  for (const [x, y] of [[36, 40], [CARD_W - 36, 40], [36, CARD_H - 40], [CARD_W - 36, CARD_H - 40]]) g.fillText(glyph, x, y)
}
export const ppSuit = (k) => PP[k] || ['?', '#000']

// cardCanvas draws a card's side ("std:AS", "std:back:1"); unknown names get
// a plain card with the name on it.
export function cardCanvas(key) {
  if (cache.has(key)) return cache.get(key)
  const c = document.createElement('canvas')
  c.width = CARD_W
  c.height = CARD_H
  const g = c.getContext('2d')
  if (key?.startsWith('std:back')) back(g, BACKS[key.split(':')[2]] || BACKS[1])
  else if (key?.startsWith('dom:')) domino(g, key.slice(4))
  else if (key?.startsWith('img:')) picture(g, key)
  else if (key?.startsWith('pp:')) piecepackTile(g, key.slice(3))
  else if (key?.startsWith('mj:')) mahjong(g, key.slice(3))
  else if (key?.startsWith('std:')) face(g, key.slice(4))
  else words(g, key?.startsWith('text:') ? key.slice(5) : key || '?')
  cache.set(key, c)
  return c
}

// cardImage is the same as a picture address, for the hand (plain HTML).
const urls = new Map()
export function cardImage(key) {
  if (!urls.has(key)) urls.set(key, cardCanvas(key).toDataURL())
  return urls.get(key)
}
