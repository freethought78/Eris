<script>
  import { isWeb } from './bridge.js'
  // Voice & video settings (a section of Settings): which microphone,
  // speakers and camera Eris uses, and how much noise is taken out of your
  // microphone (kept on this PC). Echo cancellation is on.
  import { onMount } from 'svelte'
  import { here } from './windows.js'
  // part: 'devices' (Voice & video) or 'sounds' (Settings' Sounds section).
  // table: whether the server has the table (its sounds are listed then).
  let { part = 'devices', table = true } = $props()
  import { voice } from './voice.svelte.js'
  import { hearSelf, SECONDS } from './hearself.svelte.js'
  import { RINGTONES, ring, ringtoneChoice, setRingtoneChoice, saveOwnRingtone, soundsOn, setSoundsOn, EVENTS, eventOn, setEventOn, hear, soundVolume, setSoundVolume } from './sounds.js'

  let devices = $state(null)

  onMount(() => {
    voice.listDevices().then((d) => (devices = d))
    return () => hearSelf.stop().then(() => voice.stopMicTest()) // leaving Settings ends a test
  })

  // The device in use: the one picked here, else the system's default (or,
  // for cameras, which have no default entry, the first).
  function chosen(kind) {
    const list = devices?.[kind] || []
    const picked = voice.devices[kind]
    if (picked && list.some((d) => d.deviceId === picked)) return picked
    return list.find((d) => d.deviceId === 'default')?.deviceId || list[0]?.deviceId || 'default'
  }

  // Noise reduction on your microphone (what others hear).
  const noiseModes = [
    ['strong', 'Strong', 'Removes keyboards, fans, traffic and room noise, keeping your voice. Music and game sound near your microphone are removed too.'],
    ['standard', 'Standard', 'Light: takes out steady hum. Uses the least of your PC.'],
    ['off', 'Off', 'Your microphone as it is: for a good microphone, an instrument, or a noise filter you already use (NVIDIA Broadcast, NoiseTorch...).'],
  ]

  // The meter: -80 dB (silence) to -10 dB (loud), as 0 to 100%.
  const pct = (db) => Math.max(0, Math.min(100, ((db + 80) / 70) * 100))

  // Push-to-talk's key: the next key pressed.
  let catching = $state(false)
  function catchKey() {
    catching = true
    const w = here()
    const h = (e) => {
      e.preventDefault()
      e.stopPropagation()
      w.removeEventListener('keydown', h, true)
      catching = false
      if (e.code !== 'Escape') voice.setPttKey(e.code)
    }
    w.addEventListener('keydown', h, true)
  }
  const keyName = (code) =>
    ({ Backquote: '` (backquote)', CapsLock: 'Caps Lock', ShiftLeft: 'Left Shift', ShiftRight: 'Right Shift', ControlLeft: 'Left Ctrl', ControlRight: 'Right Ctrl', AltLeft: 'Left Alt', AltRight: 'Right Alt', Space: 'Space' })[code] ||
    code.replace(/^Key|^Digit/, '').replace(/^Numpad/, 'Numpad ')

  const kinds = [
    ['audioinput', 'Microphone'],
    ['audiooutput', 'Speakers or headphones'],
    ['videoinput', 'Camera'],
  ].filter(([kind]) => kind !== 'audiooutput' || 'setSinkId' in AudioContext.prototype) // (some browsers can't choose speakers)

  // Ringtone (yours: what you hear when called) and message sounds.
  let tone = $state(ringtoneChoice())
  let sounds = $state(soundsOn())
  let soundVol = $state(Math.round(soundVolume() * 100))
  // Each event's sound on its own (Dev Notes #125); the master switch above them.
  let events = $state(Object.fromEntries(EVENTS.map(([e]) => [e, eventOn(e)])))
  let toneNote = $state('')
  function tryTone() {
    const stop = ring(tone)
    setTimeout(stop, 3000)
  }
  async function ownTone() {
    const f = await new Promise((resolve) => {
      const input = Object.assign(here().document.createElement('input'), { type: 'file', accept: 'audio/*' })
      input.onchange = () => resolve(input.files[0] || null)
      input.oncancel = () => resolve(null)
      input.click()
    })
    if (!f) return
    await saveOwnRingtone(f)
    tone = 'own'
    setRingtoneChoice('own')
    toneNote = `Your ringtone: ${f.name}`
  }
</script>

<div class="devices">
  <h2>{part === 'sounds' ? 'Sounds' : 'Voice & video'}</h2>
  {#if part === 'sounds'}
      <label>
        Ringtone (what you hear when someone calls you)
        <span class="tone">
          <select value={tone} onchange={(e) => ((tone = e.target.value), setRingtoneChoice(tone))}>
            {#each Object.entries(RINGTONES) as [k, r] (k)}<option value={k}>{r.name}</option>{/each}
            <option value="own">My own sound</option>
          </select>
          <button type="button" onclick={tryTone}>▶ Try</button>
          <button type="button" onclick={ownTone}>Choose a sound file...</button>
        </span>
        {#if toneNote}<span class="muted small hint">{toneNote}</span>{/if}
      </label>
      <div class="group">
        <span class="title">Sounds</span>
        <label class="choice"><input type="checkbox" checked={sounds} onchange={(e) => ((sounds = e.target.checked), setSoundsOn(sounds))} /> Play sounds for these (all of them on or off)</label>
        <label class="choice">Volume <input type="range" min="0" max="100" step="5" value={soundVol} disabled={!sounds} oninput={(e) => ((soundVol = Number(e.target.value)), setSoundVolume(soundVol / 100))} onchange={() => hear('mention')} /> {soundVol}%</label>
        <div class="events" class:off={!sounds}>
          {#each EVENTS.filter(([e]) => table || (e !== 'turn' && e !== 'nudge')) as [e, label] (e)}
            <span class="event">
              <label class="choice"><input type="checkbox" checked={events[e]} disabled={!sounds} onchange={(ev) => ((events[e] = ev.target.checked), setEventOn(e, ev.target.checked))} /> {label}</label>
              <button class="try" title="Hear it" disabled={!sounds || !events[e]} onclick={() => hear(e)}>▶</button>
            </span>
          {/each}
        </div>
      </div>
  {:else}
    {#if !devices}
      <p class="muted">Looking for your devices...</p>
    {:else}
      {#each kinds as [kind, label]}
        <label>
          {label}
          <select value={chosen(kind)} onchange={(e) => voice.setDevice(kind, e.target.value)}>
            {#if !devices[kind].length}<option value="default">{devices.failed ? "Couldn't list them" : 'None found'}</option>{/if}
            {#each devices[kind] as d (d.deviceId)}
              <option value={d.deviceId}>{d.label || (d.deviceId === 'default' ? 'Default' : kind)}</option>
            {/each}
          </select>
        </label>
      {/each}
      <label>
        Noise reduction
        <select value={voice.noise} onchange={(e) => voice.setNoise(e.target.value)}>
          {#each noiseModes as [value, name] (value)}
            <option {value}>{name}</option>
          {/each}
        </select>
        <span class="muted small hint">{noiseModes.find(([v]) => v === voice.noise)?.[2]}</span>
      </label>
      <label class="choice">
        <input type="checkbox" checked={voice.evenOut} onchange={(e) => voice.setEvenOut(e.target.checked)} />
        Even out voices: quiet and loud people come out about as loud (before each person's own volume)
      </label>
      <div class="group">
        <span class="title">Send my voice</span>
        <label class="choice"><input type="radio" name="mode" checked={voice.inputMode === 'voice'} onchange={() => voice.setInputMode('voice')} /> When I speak</label>
        <label class="choice"><input type="radio" name="mode" checked={voice.inputMode === 'ptt'} onchange={() => voice.setInputMode('ptt')} /> Push to talk</label>
        <label class="choice"><input type="radio" name="mode" checked={voice.inputMode === 'ptm'} onchange={() => voice.setInputMode('ptm')} /> When I speak, with a key to mute</label>
        {#if voice.inputMode !== 'voice'}
          <div class="ptt">
            <button onclick={catchKey}>{catching ? 'Press a key...' : keyName(voice.pttKey)}</button>
            <select value={voice.keyStyle} onchange={(e) => voice.setKeyStyle(e.target.value)} aria-label="How the key works">
              <option value="hold">Hold it</option>
              <option value="toggle">Press to switch</option>
            </select>
          </div>
          <span class="muted small hint">
            {#if voice.inputMode === 'ptt'}{voice.keyStyle === 'hold' ? 'Hold the key down to talk' : 'Press the key to start talking, and press it again to stop'}
            {:else}{voice.keyStyle === 'hold' ? 'Hold the key to mute yourself for a moment' : 'Press the key to mute, and again to unmute'}{/if}{isWeb || voice.keyProblem ? (isWeb ? ' while this tab has focus.' : ' while Eris has focus.') : ', even in a game.'}
            {voice.state && voice.pttDown ? (voice.inputMode === 'ptt' ? 'Talking now.' : 'Muted now.') : ''}
          </span>
          {#if voice.keyProblem}<span class="small keyproblem">{voice.keyProblem}.</span>{/if}
        {/if}
        {#if voice.inputMode !== 'ptt'}
          <div class="meter" title="Your microphone's level now; the line is the sensitivity">
            <div class="bar" class:on={voice.sending} style="width: {pct(voice.micLevel)}%"></div>
            <div class="mark" style="left: {pct(voice.sensitivity)}%"></div>
          </div>
          <input type="range" min="-80" max="-10" step="1" value={voice.sensitivity} oninput={(e) => voice.setSensitivity(Number(e.target.value))} aria-label="Sensitivity" />
          <span class="muted small hint">Your voice goes out when it's louder than the line ({voice.sensitivity} dB). Speak and watch the bar: set the line just below it, above the quiet between your words. </span>
          {#if !voice.state}
            <button class="test" onclick={() => (voice.testing ? voice.stopMicTest() : voice.startMicTest())}>{voice.testing ? 'Stop the test' : 'Test my microphone'}</button>
          {/if}
        {/if}
      </div>
      <div class="group">
        <span class="title">How you sound to others</span>
        <span class="muted small hint">Your voice after everything a call does to it: noise reduction, your sensitivity{voice.inputMode === 'voice' ? '' : ' and key'}, and evening-out.{voice.inputMode === 'ptt' ? ` ${voice.keyStyle === 'hold' ? 'Hold' : 'Press'} your key to talk.` : ''}</span>
        <div class="self">
          {#if hearSelf.state === 'recording'}
            <button class="test on" onclick={() => hearSelf.played()}>Recording: {hearSelf.left} s left. Play it now</button>
          {:else if hearSelf.state === 'playing'}
            <button class="test on" onclick={() => hearSelf.stop()}>Playing it back. Stop</button>
          {:else}
            <button class="test" onclick={() => hearSelf.record()}>Record {SECONDS} seconds and play it back</button>
          {/if}
          <button class="test" class:on={hearSelf.state === 'live'} onclick={() => (hearSelf.state === 'live' ? hearSelf.stop() : hearSelf.live())}>{hearSelf.state === 'live' ? 'Stop listening' : 'Listen live'}</button>
        </div>
        <span class="muted small hint">Wear headphones to listen live: from speakers your voice goes back into the microphone. The recording stays on this PC and is gone once it has played.</span>
        {#if hearSelf.error}<span class="small keyproblem">{hearSelf.error}</span>{/if}
      </div>
      <p class="muted small">Echo cancellation is on. Changes apply straight away, also in a call.</p>
    {/if}
  {/if}
</div>

<style>
  /* Only as tall as its contents: in Settings' full-height area the grid
     otherwise spread the extra height over its rows, stretching the menus
     and leaving each title nearer the menu above (Dev Notes). */
  .devices { display: grid; gap: 22px; max-width: 460px; align-content: start; align-self: start; flex: 1; }
  h2 { margin: 0; font-size: 18px; text-transform: none; letter-spacing: 0; color: var(--text); }
  /* Each title sits right on top of its own menu, well apart from the one above. */
  label { display: grid; gap: 6px; align-content: start; font-size: 13px; font-weight: 600; }
  select { font: inherit; font-weight: 400; color: var(--text); background: var(--bg); border: 1px solid var(--border); border-radius: var(--radius); padding: 6px 8px; }
  .small { font-size: 12px; margin: 0; }
  .hint { font-weight: 400; }
  .group { display: grid; gap: 6px; font-size: 13px; }
  .title { font-weight: 600; }
  .choice { display: flex; align-items: center; gap: 8px; font-weight: 400; }
  .choice input { width: auto; }
  .meter { position: relative; height: 8px; border-radius: 4px; background: var(--bg); border: 1px solid var(--border); overflow: hidden; }
  .meter .bar { height: 100%; background: var(--muted); transition: width 0.08s; }
  .meter .bar.on { background: var(--good); }
  .meter .mark { position: absolute; top: -2px; bottom: -2px; width: 2px; background: var(--warn); }
  .test { justify-self: start; padding: 4px 12px; font-size: 13px; }
  .test.on { border-color: var(--good); }
  .self { display: flex; flex-wrap: wrap; gap: 8px; }
  .tone { display: flex; gap: 6px; align-items: center; font-weight: 400; }
  .tone select { flex: 1; }
  .tone button { padding: 5px 10px; font-size: 13px; }
  .ptt { display: flex; align-items: center; gap: 10px; }
  .ptt button { min-width: 140px; }
  .events { display: grid; gap: 2px; padding-left: 22px; }
  .events.off { opacity: 0.55; }
  .event { display: flex; align-items: center; gap: 6px; }
  .event .try { padding: 0 6px; font-size: 10px; line-height: 18px; }
  .keyproblem { color: var(--warn); }
</style>
