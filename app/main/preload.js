// The window's only way to the main process: a few named calls.
const { contextBridge, ipcRenderer, webFrame } = require('electron')

contextBridge.exposeInMainWorld('eris', {
  track: ipcRenderer.sendSync('eris-track'), // Eris or Eris Test (DESIGN.md 16.37)
  info: () => ipcRenderer.invoke('info'),
  zoom: (f) => webFrame.setZoomFactor(f), // the whole window's size (Shift+wheel)
  loadServers: () => ipcRenderer.invoke('servers-load'),
  saveServers: (list) => ipcRenderer.invoke('servers-save', list),
  identityLoad: () => ipcRenderer.invoke('identity-load'),
  identitySave: (id) => ipcRenderer.invoke('identity-save', id),
  api: (req) => ipcRenderer.invoke('api', req),
  pin: (address, pin) => ipcRenderer.invoke('pin', { address, pin }),
  pinOf: (address) => ipcRenderer.invoke('pin-of', address),
  upload: (req) => ipcRenderer.invoke('upload', req),
  onUploadProgress: (fn) => {
    const h = (_e, p) => fn(p)
    ipcRenderer.on('upload-progress', h)
    return () => ipcRenderer.removeListener('upload-progress', h)
  },
  download: (url) => ipcRenderer.invoke('download', url),
  testShot: (name, ofSettings) => ipcRenderer.invoke('test-shot', name, ofSettings),
  hostStatus: () => ipcRenderer.invoke('host-status'),
  hostStart: () => ipcRenderer.invoke('host-start'),
  hostAction: (what) => ipcRenderer.invoke('host-action', what),
  hostLog: () => ipcRenderer.invoke('host-log'),
  hostPublic: (name) => ipcRenderer.invoke('host-public', name),
  logTail: (file) => ipcRenderer.invoke('log-tail', file),
  systemEvents: (minutes) => ipcRenderer.invoke('system-events', minutes),
  pinMove: (m) => ipcRenderer.invoke('pin-move', m),
  hostAddIcon: () => ipcRenderer.invoke('host-add-icon'),
  onPickShare: (fn) => {
    const h = (_e, data) => fn(data)
    ipcRenderer.on('pick-share', h)
    return () => ipcRenderer.removeListener('pick-share', h)
  },
  shareMainScreenNext: () => ipcRenderer.invoke('share-main-screen-next'),
  clipboardFiles: () => ipcRenderer.invoke('clipboard-files'),
  focusWindow: () => ipcRenderer.invoke('focus-window'),
  frontSettings: (name) => ipcRenderer.invoke('front-settings', name),
  idleSeconds: () => ipcRenderer.invoke('idle-seconds'),
  voiceState: (s) => ipcRenderer.invoke('voice-state', s),
  appSettings: (change) => ipcRenderer.invoke('app-settings', change),
  pushToTalk: (code) => ipcRenderer.invoke('push-to-talk', code),
  preview: (url) => ipcRenderer.invoke('link-preview', url),
  padReader: (on) => ipcRenderer.invoke('pad-reader', on),
  padDriver: () => ipcRenderer.invoke('pad-driver'),
  installPadDriver: () => ipcRenderer.invoke('pad-driver-install'),
  screenSpecs: () => ipcRenderer.invoke('screen-specs'),
  onCertRefused: (fn) => {
    const h = (_e, host) => fn(host)
    ipcRenderer.on('cert-refused', h)
    return () => ipcRenderer.removeListener('cert-refused', h)
  },
  onNetMoved: (fn) => ipcRenderer.on('net-moved', () => fn()),
  onNetChange: (fn) => {
    const h = () => fn()
    ipcRenderer.on('net-change', h)
    return () => ipcRenderer.removeListener('net-change', h)
  },
  vpnStatus: () => ipcRenderer.invoke('vpn-status'),
  linkStart: (fp, via) => ipcRenderer.invoke('link-start', { fp, via }),
  vpnBypass: (on) => ipcRenderer.invoke('vpn-bypass', on),
  pcSound: (on) => ipcRenderer.invoke('pc-sound', on),
  onPcSound: (fn, end) => {
    const h = (_e, b) => fn(b)
    const e = (_e, why) => end(why)
    ipcRenderer.on('pc-sound', h)
    ipcRenderer.on('pc-sound-end', e)
    return () => {
      ipcRenderer.removeListener('pc-sound', h)
      ipcRenderer.removeListener('pc-sound-end', e)
    }
  },
  onPadState: (fn) => {
    const h = (_e, line) => fn(line)
    ipcRenderer.on('pad-state', h)
    return () => ipcRenderer.removeListener('pad-state', h)
  },
  onPttNote: (fn) => {
    const h = (_e, text) => fn(text)
    ipcRenderer.on('ptt-note', h)
    return () => ipcRenderer.removeListener('ptt-note', h)
  },
  onPtt: (fn) => {
    const h = (_e, data) => fn(data.down)
    ipcRenderer.on('ptt', h)
    return () => ipcRenderer.removeListener('ptt', h)
  },
  onPasteFiles: (fn) => {
    const h = (_e, data) => fn(data)
    ipcRenderer.on('paste-files', h)
    return () => ipcRenderer.removeListener('paste-files', h)
  },
  sharePicked: (n, id, audio) => ipcRenderer.invoke('share-picked', { n, id, audio }),
  startHelper: (role, opts) => ipcRenderer.invoke('helper-start', { role, opts }),
  stopHelper: (role) => ipcRenderer.invoke('helper-stop', role),
  sendHelper: (role, msg) => ipcRenderer.invoke('helper-send', { role, msg }),
  ffmpegStatus: () => ipcRenderer.invoke('ffmpeg-status'),
  onFfmpeg: (fn) => {
    const h = (_e, s) => fn(s)
    ipcRenderer.on('ffmpeg', h)
    return () => ipcRenderer.removeListener('ffmpeg', h)
  },
  updateStatus: () => ipcRenderer.invoke('update-status'),
  checkUpdate: () => ipcRenderer.invoke('update-check'),
  downloadUpdate: () => ipcRenderer.invoke('update-download'),
  installUpdate: () => ipcRenderer.invoke('update-install'),
  onUpdate: (fn) => {
    const h = (_e, data) => fn(data)
    ipcRenderer.on('update', h)
    return () => ipcRenderer.removeListener('update', h)
  },
  onHelper: (fn) => {
    const h = (_e, data) => fn(data)
    ipcRenderer.on('helper', h)
    return () => ipcRenderer.removeListener('helper', h)
  },
})
