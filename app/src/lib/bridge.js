// What the interface asks of the PC: Electron's preload (app/main/preload.js)
// puts it on window.eris. Keeping every such call behind this one name lets a
// web or phone version of Eris supply its own later (DESIGN.md 17).
export const bridge = window.eris
