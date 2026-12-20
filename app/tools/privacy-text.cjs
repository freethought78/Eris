// Before packing: PRIVACY.md as plain text for the Windows installer's
// privacy page (build/installer.nsh), so the two can't drift apart. Plain
// ASCII: the installer's reading of other encodings came back empty. Made for
// each build, not committed.
const fs = require('node:fs')
const path = require('node:path')

module.exports = async () => {
  const md = fs.readFileSync(path.join(__dirname, '..', '..', 'PRIVACY.md'), 'utf8')
  const out = []
  let para = [] // a paragraph's lines, joined: the box wraps by itself
  const end = () => {
    if (para.length) out.push(para.join(' '), '')
    para = []
  }
  for (const line of md.split('\n')) {
    if (!line.trim()) end()
    else if (/^#+ /.test(line)) {
      end()
      out.push(line.replace(/^#+ /, '').toUpperCase(), '')
    } else if (/^- /.test(line)) {
      end()
      para.push('- ' + line.slice(2))
    } else para.push(line.trim())
  }
  end()
  const text = out
    .join('\r\n')
    .replace(/\[([^\]]+)\]\((https?:[^)]+)\)/g, '$1 ($2)')
    .replace(/\*\*([^*]+)\*\*/g, '$1')
    .replace(/`([^`]+)`/g, '$1')
  const odd = [...new Set(text.match(/[^\x00-\x7f]/g) || [])]
  if (odd.length) throw new Error(`PRIVACY.md has characters the installer can't show: ${odd.join(' ')}`)
  fs.writeFileSync(path.join(__dirname, '..', 'build', 'privacy.txt'), text)
}
