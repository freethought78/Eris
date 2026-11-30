// What you can do to a member from a menu or their card: message, mention,
// copy their name; for the owner and admins, roles, remove and ban (the
// server checks each of these too).
import { setPicture } from './picture.svelte.js'
import { ask } from './ask.svelte.js'
import { rolesFor } from './roles.svelte.js'

export function memberActions(conn, m, { onclose = () => {} } = {}) {
  const you = conn.you
  const me = m.id === you?.id
  const canRole = you?.role === 'owner' && !me && m.role !== 'owner'
  const adminish = (x) => x.role === 'owner' || x.role === 'admin' || (x.roles || []).some((id) => conn.roles.find((r) => r.id === id && r.perms & (conn.permList.find((p) => p.key === 'admin')?.bit || 0)))
  // Administrators only by the owner; others by those allowed (the server checks).
  const outranks = you?.role === 'owner' || !adminish(m)
  const canRemove = !me && m.role !== 'owner' && outranks && conn.can('remove')
  const canBan = !me && m.role !== 'owner' && outranks && conn.can('ban')
  const canPicture = !me && m.role !== 'owner' && outranks && conn.can('admin')
  const canRoles = m.role !== 'owner' && conn.can('roles') && conn.roles.length > 0
  const remove = (ban) => {
    const what = ban
      ? `Ban ${m.name}?\n\nThey're removed now, and can't join again from their internet address until you lift the ban.`
      : `Remove ${m.name} from this server?\n\nThey're disconnected now. They can join again with the join link, as a new member.`
    if (confirm(what)) {
      conn.removeMember(m.id, ban)
      onclose()
    }
  }
  return [
    me ? null : { label: 'Message', onclick: () => conn.openDM(m.id) },
    me ? null : { label: 'Call', onclick: () => conn.call(m.id) },
    me ? null : { label: 'Whisper...', onclick: async () => { const t = await ask(`Whisper to ${m.name} (a private message that sounds for them):`); if (t?.trim()) conn.whisper(m.id, t.trim()) } },
    me ? null : { label: 'Mention', onclick: () => window.dispatchEvent(new CustomEvent('eris-mention', { detail: m.name })) },
    { label: 'Copy name', onclick: () => navigator.clipboard.writeText(m.name) },
    canRole || canRemove || canBan || canRoles || canPicture ? 'sep' : null,
    // Move members (Dev Notes #102): to another room's call, as dragging does.
    ...(conn.voice[m.id] && conn.can('move')
      ? conn.roomList.filter((r) => r.access && r.id !== conn.voice[m.id]).slice(0, 10)
          .map((r) => ({ label: `Move to #${r.name}'s call`, onclick: () => conn.moveMember(m.id, r.id) }))
      : []),
    canRoles ? { label: 'Roles...', onclick: () => rolesFor(conn, m) } : null,
    canRole && m.role !== 'admin' ? { label: 'Make admin', onclick: () => conn.setRole(m.id, 'admin') } : null,
    canRole && m.role === 'admin' ? { label: 'Make member (not admin)', onclick: () => conn.setRole(m.id, 'member') } : null,
    canPicture ? { label: 'Change their picture...', onclick: async () => { const err = await setPicture(conn, m.id); if (err) alert(err) } } : null,
    canRemove ? { label: 'Remove from server...', danger: true, onclick: () => remove(false) } : null,
    canBan ? { label: 'Ban...', danger: true, onclick: () => remove(true) } : null,
  ]
}
