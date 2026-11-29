// Giving a member roles: the dialog (MemberRoles.svelte, in App) opens for
// one member of one server.
export const memberRoles = $state({ conn: null, member: null })

export function rolesFor(conn, member) {
  memberRoles.conn = conn
  memberRoles.member = member
}
