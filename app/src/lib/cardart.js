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

function back(g) {
  rounded(g, CARD_W, CARD_H, 14)
  g.fillStyle = '#fbfaf6'
  g.fill()
  g.save()
  g.beginPath()
  g.rect(12, 12, CARD_W - 24, CARD_H - 24)
  g.clip()
  g.fillStyle = '#23468f'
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

// cardCanvas draws a card's side ("std:AS", "std:back:1"); unknown names get
// a plain card with the name on it.
export function cardCanvas(key) {
  if (cache.has(key)) return cache.get(key)
  const c = document.createElement('canvas')
  c.width = CARD_W
  c.height = CARD_H
  const g = c.getContext('2d')
  if (key?.startsWith('std:back')) back(g)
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
