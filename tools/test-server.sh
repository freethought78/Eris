#!/usr/bin/env bash
# The test server (DESIGN.md 16.37): a second eris-server on the VPS beside
# the real one, running the release candidates. It's up only while there are
# candidates not yet promoted; down (stopped, its data kept) otherwise.
# Anyone with its link may join; members arrive as themselves, by their
# account keys (its members are copied from the real server the first time,
# without tokens, messages or files).
#
#   tools/test-server.sh up        start it (made the first time) on the newest candidate
#   tools/test-server.sh update    the same while it runs
#   tools/test-server.sh down      stop it (data kept)
#   tools/test-server.sh link      print its join link
#
# test.erischat.net: TCP and UDP 7310 (UDP 7312 for the network check) for
# the apps; browsers (the web client at test-app.erischat.net) on 8443, its
# certificate from Let's Encrypt through port 80. Run from this PC: it works
# over ssh, as the owner's VPS operator.
set -euo pipefail
VPS="ubuntu@vps-ff5cc46e.vps.ovh.us"
KEY="$HOME/.ssh/eris_vps"
on() { ssh -i "$KEY" "$VPS" "$@"; }

case "${1:-}" in
  up)
    on sudo bash -s <<'EOF'
set -euo pipefail
D=/var/lib/eris-test; P=/opt/eris-test
if [ ! -f "$D/eris.db" ]; then
  echo "== making the test server's data from the real server's members and rooms"
  install -d -o eris -g eris -m 775 "$D" "$P"
  sqlite3 /var/lib/eris/eris.db ".backup $D/eris.db"
  for d in avatars emoji packpics; do [ -d /var/lib/eris/$d ] && cp -a /var/lib/eris/$d "$D/"; done
  [ -f /var/lib/eris/server-icon ] && cp -a /var/lib/eris/server-icon "$D/"
  python3 - "$D" <<'PY'
import json, os, secrets, sqlite3, sys
d = sys.argv[1]
db = sqlite3.connect(os.path.join(d, 'eris.db'))
have = {r[0] for r in db.execute("SELECT name FROM sqlite_master WHERE type='table'")}
# No messages, files, sessions or anything else of the real server's life:
# only who's a member (with their account keys), roles and rooms.
for t in ['messages', 'files', 'reactions', 'polls', 'poll_votes', 'sessions', 'r2_trash', 'tables',
          'test_results', 'usage', 'dm_closed', 'invites', 'done_once', 'wallets']:
    if t in have:
        db.execute(f'DELETE FROM {t}')
db.execute("DELETE FROM rooms WHERE private = 'dm' OR temporary = 1")
for (i,) in db.execute('SELECT id FROM members').fetchall():  # nobody's token works here
    db.execute("UPDATE members SET token_hash = ?, last_ip = '' WHERE id = ?", ('none-' + secrets.token_hex(16), i))
db.commit(); db.execute('VACUUM'); db.close()
s = json.load(open('/var/lib/eris/settings.json'))
s.update({'name': 'Eris Test', 'server_password': '', 'message_retention_days': 14, 'file_retention_days': 14,
          'max_file_mb': 50, 'max_storage_gb': 2, 'report_room': 0})
json.dump(s, open(os.path.join(d, 'settings.json'), 'w'), indent=2)
PY
  rm -f "$D"/eris.db-wal "$D"/eris.db-shm
  chown -R eris:eris "$D" "$P"
fi
# The newest candidate (the rolling "test" release), compressed, checked
# against its SHA256SUMS; put in place only if it's different.
T=$(mktemp -d); cd "$T"
base=https://github.com/freethought78/Eris/releases/download/test
curl -fsSL -o SHA256SUMS "$base/SHA256SUMS"
curl -fsSL "$base/eris-server-linux-amd64.gz" | gunzip > eris-server-linux-amd64
grep ' eris-server-linux-amd64$' SHA256SUMS | sha256sum -c --quiet
if ! cmp -s eris-server-linux-amd64 "$P/eris-server"; then
  install -o eris -g eris -m 755 eris-server-linux-amd64 "$P/eris-server.new" && mv -f "$P/eris-server.new" "$P/eris-server"
fi
cd /; rm -rf "$T"
cat > /etc/systemd/system/eris-test.service <<'UNIT'
[Unit]
Description=Eris test server (release candidates, DESIGN.md 16.37)
After=network-online.target
Wants=network-online.target

[Service]
User=eris
Group=eris
AmbientCapabilities=CAP_NET_BIND_SERVICE
ExecStart=/opt/eris-test/eris-server -data /var/lib/eris-test -addr :7310 -public test.erischat.net -router no -via off -limits /etc/eris/limits.json -web test.erischat.net -web-addr :8443 -web-app https://test-app.erischat.net
Restart=always
RestartSec=5
NoNewPrivileges=true
ProtectSystem=strict
ProtectHome=true
PrivateTmp=true
ReadWritePaths=/var/lib/eris-test /opt/eris-test
LimitNOFILE=65536

[Install]
WantedBy=multi-user.target
UNIT
for p in 7310/tcp 7310/udp 7312/udp 8443/tcp 80/tcp; do ufw allow "$p" comment 'Eris test server' >/dev/null; done
systemctl daemon-reload
systemctl enable --now eris-test >/dev/null 2>&1
systemctl restart eris-test
sleep 2; systemctl is-active eris-test; /opt/eris-test/eris-server -version
EOF
    ;;
  update) exec "$0" up ;;
  down)
    on 'sudo systemctl disable --now eris-test && echo "test server stopped (data kept in /var/lib/eris-test)"' ;;
  link)
    on "sudo journalctl -u eris-test --no-pager | grep -o 'eris://[^ ]*' | tail -1" ;;
  *) echo "usage: tools/test-server.sh up|update|down|link" >&2; exit 1 ;;
esac
