// The Arcade's page (arcade.html). A game file the host picks plays in
// EmulatorJS (fetched from its own site, cdn.emulatorjs.org); browser game
// sites open in this window. window.arcade (arcade-preload.js) only turns
// controllers into keys, when asked.
const cores = {
  nes: 'nes', fds: 'nes', unf: 'nes', sfc: 'snes', smc: 'snes', gb: 'gb', gbc: 'gb', gba: 'gba',
  md: 'segaMD', gen: 'segaMD', smd: 'segaMD', bin: 'segaMD', sms: 'segaMS', gg: 'segaGG',
  n64: 'n64', z64: 'n64', v64: 'n64', pce: 'pce', a26: 'atari2600',
}

document.getElementById('rom').addEventListener('change', (e) => {
  const f = e.target.files?.[0]
  if (!f) return
  const ext = f.name.split('.').pop().toLowerCase()
  const core = cores[ext]
  if (!core) return alert(`Eris doesn't know which console ".${ext}" files are for. Try a file ending in ${Object.keys(cores).map((k) => '.' + k).join(', ')}.`)
  document.title = f.name.replace(/\.[^.]+$/, '') + ' - Arcade'
  document.body.classList.add('playing')
  window.EJS_player = '#game'
  window.EJS_core = core
  window.EJS_gameName = f.name.replace(/\.[^.]+$/, '')
  window.EJS_gameUrl = URL.createObjectURL(f)
  window.EJS_pathtodata = 'https://cdn.emulatorjs.org/stable/data/'
  window.EJS_startOnLoaded = true
  window.EJS_color = '#5b7fe0'
  const s = document.createElement('script')
  s.src = 'https://cdn.emulatorjs.org/stable/data/loader.js'
  s.onerror = () => alert("The emulator couldn't be fetched from cdn.emulatorjs.org. Is this PC online?")
  document.body.appendChild(s)
})

for (const b of document.querySelectorAll('.sites button')) {
  b.addEventListener('click', () => {
    window.arcade?.keys(document.getElementById('keys').checked)
    location.href = b.dataset.url
  })
}
