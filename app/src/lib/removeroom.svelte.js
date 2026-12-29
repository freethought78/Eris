// Deleting a room (from its settings, or a right-click on one you can't go
// in). What it keeps in Files goes with it, so whoever deletes it sees which
// files first (the owner, 2026-12-28; RoomRemove.svelte, in App.svelte).
import { front } from './windows.js'

class Removing {
  at = $state.raw(null) // {room, files: [{path, size}] or null (not ours to see), count, bytes, resolve, win}
}
export const removing = new Removing()

// removeRoom: true once it's on its way out.
export async function removeRoom(conn, room) {
  if (!room.private && conn.roomList.filter((r) => !r.private).length < 2) return (alert("A server keeps at least one room that's open to everybody: add another first."), false)
  const kept = await conn.keptIn(room.id)
  if (kept.error) return (alert(kept.error), false)
  if (!kept.count) {
    const unseen = room.access ? '' : "You can't see what's in it, and "
    if (!confirm(`Delete #${room.name} with all its messages and files? ${unseen}${unseen ? 'this' : 'This'} can't be undone.`)) return false
  } else if (!(await new Promise((resolve) => (removing.at = { room, ...kept, resolve, win: front() })))) return false
  conn.deleteRoom(room.id, kept.count)
  return true
}
