// The one-time link mailbox (DESIGN.md 16.36), a Cloudflare Pages Function
// beside the web client (app.erischat.net/api/link/ID), never on an Eris
// server. It holds only what a member's app encrypted (their account key and
// server list, under a secret that stays in the link, after "#"): it can't
// read it. A blob is handed out once and deleted, or gone after 10 minutes.
//
//   PUT /api/link/ID   the encrypted blob (at most 64 KB; an ID is used once)
//   GET /api/link/ID   the blob, deleted as it's handed out

const ID = /^[A-Za-z0-9_-]{22,64}$/
const MAX = 64 * 1024
const cors = {
  'Access-Control-Allow-Origin': '*', // the desktop app asks too (it's ciphertext)
  'Access-Control-Allow-Methods': 'GET, PUT',
  'Access-Control-Allow-Headers': 'Content-Type',
  'Cache-Control': 'no-store',
}

export async function onRequestOptions() {
  return new Response(null, { status: 204, headers: cors })
}

export async function onRequestPut({ params, request, env }) {
  if (!ID.test(params.id)) return new Response('bad id', { status: 400, headers: cors })
  const body = await request.arrayBuffer()
  if (body.byteLength === 0 || body.byteLength > MAX) return new Response('too big', { status: 413, headers: cors })
  if (await env.LINKS.get(params.id)) return new Response('used', { status: 409, headers: cors })
  await env.LINKS.put(params.id, body, { expirationTtl: 600 })
  return new Response(null, { status: 204, headers: cors })
}

export async function onRequestGet({ params, env }) {
  if (!ID.test(params.id)) return new Response('bad id', { status: 400, headers: cors })
  const blob = await env.LINKS.get(params.id, { type: 'arrayBuffer' })
  if (!blob) return new Response('this link was used, or has run out', { status: 404, headers: cors })
  await env.LINKS.delete(params.id)
  return new Response(blob, { headers: { ...cors, 'Content-Type': 'application/octet-stream' } })
}
