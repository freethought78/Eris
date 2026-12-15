// Which track this is (DESIGN.md 16.37): the stable Eris, or Eris Test, which
// rolls with the release candidates and joins only the test server. Decided
// where it runs, not when it's built, so one build serves both (16.38): the
// installed app says (preload), and the web client goes by its address.
export const TEST = window.eris ? window.eris.track === 'test' : /^test-app\./.test(location.hostname)

// While Eris is in development (Dev Notes #149): the owner's server (or, for
// Eris Test, the test server), offered to every fresh install so testers can
// get in without being sent the link. Its join link (address and certificate
// fingerprint) is public for now. WEB_SERVER: the same server for browsers.
export const DEV_SERVER = TEST
  ? 'eris://test.erischat.net:7310#33wz89r5JuiD9d4Bjq758SVOw5ESEAaPqFN7xnVzhd8'
  : 'eris://ft.erischat.net:7300#a1cu4JOcC4uaKDkmP7tGrjh_uUzRguNPFeVH_fz-YI0'
export const WEB_SERVER = TEST ? 'test.erischat.net:8443' : 'ft.erischat.net'

// The web client, and beside it the one-time link mailbox (DESIGN.md 16.35, 16.36).
export const LINK_BASE = TEST ? 'https://test-app.erischat.net' : 'https://app.erischat.net'
