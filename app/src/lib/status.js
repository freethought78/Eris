// How a member is shown. Their status is what they chose; Online shows as Away
// while nobody is using any Eris they have open (idle: the server works it
// out from what each one says, and stores nothing: DESIGN.md 16.48).
export const IDLE_AFTER = 600 // seconds
export const shownStatus = (m) => (m.status === 'online' && m.idle ? 'away' : m.status)
