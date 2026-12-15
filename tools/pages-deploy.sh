#!/usr/bin/env bash
# Puts the web client or the website on Cloudflare Pages (free; nothing on
# the Eris servers): app (app/dist, the web client, project eris-app at
# app.erischat.net), test (app/dist built as Eris Test, project eris-test at
# test-app.erischat.net: DESIGN.md 16.37) or site (site/, the landing page,
# project erischat at erischat.net). tools/release.sh runs "app" after
# publishing a release and "test" after a candidate, so each web client is
# the version of its own track.
#
#   tools/pages-deploy.sh app|test|site
#
# Needs a Cloudflare API token allowed only to edit Pages and Workers KV
# (the one-time link mailbox, web/functions: DESIGN.md 16.36), made by the
# owner and kept in ~/.config/Eris-claude/cloudflare-pages.env:
#   CLOUDFLARE_API_TOKEN=...
#   CLOUDFLARE_ACCOUNT_ID=...
set -euo pipefail
R=$(cd "$(dirname "$0")/.." && pwd)
ENV="$HOME/.config/Eris-claude/cloudflare-pages.env"
[ -f "$ENV" ] || { echo "no $ENV: the Pages token isn't set up" >&2; exit 1; }
set -a; . "$ENV"; set +a
case "${1:-}" in
  app) DIR="$R/app/dist"; PROJECT=eris-app; DOMAIN=app.erischat.net ;;
  test) DIR="$R/app/dist"; PROJECT=eris-test; DOMAIN=test-app.erischat.net ;;
  site) DIR="$R/site"; PROJECT=erischat; DOMAIN= ;;
  *) echo "usage: tools/pages-deploy.sh app|test|site" >&2; exit 1 ;;
esac
[ -f "$DIR/index.html" ] || { echo "nothing built in $DIR" >&2; exit 1; }
# Pinned: newer wranglers turn a new Pages project into a Workers one, which
# doesn't run our Pages Functions as they are; projects are made through
# Cloudflare's API below (classic Pages, like the website's).
export WRANGLER_HIDE_BANNER=true
W="npx --yes wrangler@4.20.0"
# The project (and its own address) the first time.
CF="https://api.cloudflare.com/client/v4/accounts/$CLOUDFLARE_ACCOUNT_ID/pages/projects"
if ! curl -fsS "$CF/$PROJECT" -H "Authorization: Bearer $CLOUDFLARE_API_TOKEN" >/dev/null 2>&1; then
  curl -fsS -X POST "$CF" -H "Authorization: Bearer $CLOUDFLARE_API_TOKEN" -H "Content-Type: application/json" \
    --data "{\"name\":\"$PROJECT\",\"production_branch\":\"main\"}" >/dev/null
fi
if [ -n "$DOMAIN" ] && ! curl -fsS "$CF/$PROJECT/domains/$DOMAIN" -H "Authorization: Bearer $CLOUDFLARE_API_TOKEN" >/dev/null 2>&1; then
  if true; then
    curl -fsS -X POST "https://api.cloudflare.com/client/v4/accounts/$CLOUDFLARE_ACCOUNT_ID/pages/projects/$PROJECT/domains" \
      -H "Authorization: Bearer $CLOUDFLARE_API_TOKEN" -H "Content-Type: application/json" --data "{\"name\":\"$DOMAIN\"}" >/dev/null
  fi
fi
# What's sent: a copy, with the web client's security headers (no other site
# may frame it; the account key lives in its storage), and for the web client
# the link mailbox (web/functions) with its storage (a KV namespace, made once).
ROOT=$(mktemp -d); trap 'rm -rf "$ROOT"' EXIT
OUT="$ROOT/out"; mkdir -p "$OUT"
cp -r "$DIR/." "$OUT/"
if [ "$1" = site ]; then
  # Download links (DESIGN.md 16.38): installers come only when Electron changes,
  # so /download goes wherever the current ones are, read from the installers
  # feed (tools/release.sh); before there is one, the releases page.
  py='import re,sys; t=sys.stdin.read(); m=re.search(r"^path: (\S+)", t, re.M); print(m.group(1) if m else "")'
  WIN=$(curl -fsSL https://github.com/freethought78/Eris/releases/download/eris-installers/latest.yml 2>/dev/null | python3 -I -c "$py" || true)
  LIN=$(curl -fsSL https://github.com/freethought78/Eris/releases/download/eris-installers/latest-linux.yml 2>/dev/null | python3 -I -c "$py" || true)
  PAGE=https://github.com/freethought78/Eris/releases/latest
  if [[ "$WIN" == https://* ]]; then
    PAGE=${WIN%/download/*}/tag/${WIN#*/download/}
    PAGE=${PAGE%/*} # the release page the installers are on
  else
    WIN=$PAGE
  fi
  [[ "$LIN" == https://* ]] || LIN=$PAGE
  printf '/download %s 302\n/download/windows %s 302\n/download/linux %s 302\n' "$PAGE" "$WIN" "$LIN" > "$OUT/_redirects"
  echo "   /download -> $PAGE"
else
  printf '/*\n  Content-Security-Policy: frame-ancestors '"'"'none'"'"'\n  X-Frame-Options: DENY\n  X-Content-Type-Options: nosniff\n  Referrer-Policy: no-referrer\n/index.html\n  Cache-Control: no-cache\n' > "$OUT/_headers"
  if [ -z "${LINKS_KV_ID:-}" ]; then
    LINKS_KV_ID=$($W kv namespace create eris-links 2>/dev/null | grep -oE '[0-9a-f]{32}' | head -1)
    [ -n "$LINKS_KV_ID" ] || { echo "couldn't make the link mailbox's KV namespace" >&2; exit 1; }
    echo "LINKS_KV_ID=$LINKS_KV_ID" >> "$ENV"
  fi
  cp -r "$R/web/functions" "$ROOT/"
  printf 'name = "%s"\npages_build_output_dir = "./out"\ncompatibility_date = "2026-12-01"\n\n[[kv_namespaces]]\nbinding = "LINKS"\nid = "%s"\n' "$PROJECT" "$LINKS_KV_ID" > "$ROOT/wrangler.toml"
fi
(cd "$ROOT" && $W pages deploy "$OUT" --project-name "$PROJECT" --branch main --commit-dirty=true)
echo "== $PROJECT deployed${DOMAIN:+ (https://$DOMAIN)}"
