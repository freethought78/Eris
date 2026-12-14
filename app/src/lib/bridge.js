// What the interface asks of the PC: Electron's preload (app/main/preload.js)
// puts it on window.eris; in a browser, the web version does what it can
// (web.js). Every such call goes through this one name (DESIGN.md 17).
import { webBridge } from './web.js'

export const isWeb = !window.eris
export const bridge = window.eris ?? webBridge
