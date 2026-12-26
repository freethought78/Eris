// Inviting someone, from a right-click (DESIGN.md 16.65): the small box
// (InviteBox.svelte) for a server, where it was asked for. And the choices of
// how long and for how many, kept to what your roles allow (conn.inviteRule).
class Inviting {
  at = $state.raw(null) // {conn, x, y}
  open(conn, x, y) {
    this.at = { conn, x, y }
  }
  close() {
    this.at = null
  }
}
export const inviting = new Inviting()

const HOURS = [1, 24, 72, 168, 720]
const USES = [1, 5, 10, 25, 100]
export const spanOf = (h) => (h === 1 ? '1 hour' : h < 48 && h !== 24 ? `${h} hours` : h === 24 ? '1 day' : `${Math.round(h / 24)} days`)
export const peopleOf = (n) => (n === 1 ? '1 person' : `${n} people`)
// Up to the limit, and the limit itself (0: none).
const upTo = (list, most) => (most ? [...new Set([...list.filter((v) => v < most), most])] : list)
export const hoursFor = (rule) => upTo(HOURS, rule.forever ? 0 : rule.hours)
export const usesFor = (rule) => [...upTo(USES, rule.forever ? 0 : rule.uses), ...(rule.forever || !rule.uses ? [0] : [])]
