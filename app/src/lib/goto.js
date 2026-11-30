// A message to go to once its room's chat shows (a message link, a search
// result or a pin): App sets it, Chat takes it.
export const go = { room: 0, msg: 0 }

export function goToMessage(room, msg) {
  go.room = room
  go.msg = msg
  // The room's chat may be showing already, or show in a moment.
  setTimeout(() => window.dispatchEvent(new CustomEvent('eris-goto')), 60)
}
