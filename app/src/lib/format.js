// Text formatting in chat messages, as on Discord: **bold**, *italic* or
// _italic_, __underline__, ~~strike~~, `code`, ```code blocks```, > quotes
// and ||spoilers||. Links are left alone (an underscore in an address isn't
// italics).

// A message as blocks: code blocks, and lines (each one a quote or not).
export function blocks(t) {
  const out = []
  const addLines = (s) => {
    if (!s) return
    for (const line of s.split('\n')) {
      const q = /^>\s?/.exec(line)
      out.push(q ? { quote: true, text: line.slice(q[0].length) } : { text: line })
    }
  }
  let last = 0
  for (const m of t.matchAll(/```(?:([a-z0-9+#-]{1,20})\n)?\n?([\s\S]*?)```/gi)) {
    addLines(t.slice(last, m.index).replace(/\n$/, ''))
    out.push({ code: m[2].replace(/\n$/, '') })
    last = m.index + m[0].length
    if (t[last] === '\n') last++
  }
  addLines(t.slice(last))
  return out
}

const INLINE = new RegExp(
  [
    /(?<url>(?:https?|eris):\/\/[^\s<>"]+)/.source,
    /`(?<code>[^`\n]+)`/.source,
    /\|\|(?<sp>.+?)\|\|/.source,
    /\*\*(?<b>.+?)\*\*/.source,
    /__(?<u>.+?)__/.source,
    /~~(?<s>.+?)~~/.source,
    /\*(?<i>[^*\s](?:[^*]*?[^*\s])?)\*/.source,
    /(?<![\p{L}\p{N}_])_(?<i2>[^_\s](?:[^_]*?[^_\s])?)_(?![\p{L}\p{N}_])/.source,
  ].join('|'),
  'gu',
)

// A line as runs of text, each with its styles: {text, b, i, u, s, sp, code}.
export function inline(t, style = {}) {
  const out = []
  let last = 0
  const plain = (s) => s && out.push({ ...style, text: s })
  for (const m of t.matchAll(INLINE)) {
    const g = m.groups
    plain(t.slice(last, m.index))
    last = m.index + m[0].length
    if (g.url) plain(g.url)
    else if (g.code) out.push({ ...style, code: true, text: g.code })
    else {
      const [k, v] = Object.entries(g).find(([, v]) => v !== undefined)
      out.push(...inline(v, { ...style, [k === 'i2' ? 'i' : k]: true }))
    }
  }
  plain(t.slice(last))
  return out
}

// Without the marks (for previews, notifications and search).
export function plainText(t) {
  return blocks(t)
    .map((b) => (b.code !== undefined ? b.code : inline(b.text).map((r) => (r.sp ? '▒▒▒' : r.text)).join('')))
    .join('\n')
}
