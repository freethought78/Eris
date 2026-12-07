#!/usr/bin/env bash
# Sets up a rented Linux machine (a VPS: Ubuntu 24.04 or Debian 12) to run
# an Eris server, the way DESIGN.md 16.4 and 16.11 describe. Run it once, as
# root, on the machine:
#
#   sudo bash vps-setup.sh NAME [MAX_STORAGE_GB] [MAX_FILE_MB]
#
#   NAME            the name in join links, pointed at this machine (ft.erischat.net)
#   MAX_STORAGE_GB  the machine's ceiling for files in total (default 25)
#   MAX_FILE_MB     the ceiling for one file (default 250)
#
# It:
#   - adds a user "eris" that runs the server (never root), with its data in
#     /var/lib/eris and its programs in /opt/eris (it updates itself there);
#   - downloads the newest eris-server and LiveKit from GitHub, checked
#     against the release's SHA256SUMS;
#   - writes /etc/eris/limits.json, the machine's ceilings, which the owner's
#     settings in the app can't exceed (so the disk, and the cost, stay put);
#   - runs it as a systemd service, started at boot and again if it stops,
#     with no router ports (-router no);
#   - opens only SSH and Eris's ports in the firewall (TCP 7300, UDP 7300 and 7302 for
#     its STUN, UDP 7301 for voice);
#   - raises the UDP buffer ceiling LiveKit asks for (voice bursts);
#   - turns on automatic security updates;
#   - turns off SSH password logins, only if a key is already set up for
#     root or for the user running this (so nobody gets locked out);
#   - backs up the database and the small things (pictures, keys, settings)
#     every night into /var/backups/eris, keeping 7, and writes the
#     backup-stamp the daily check looks at. Shared files aren't copied (the
#     disk would fill); the provider's own daily backup covers the machine.
#
# Moving an existing server here: stop it at home, copy its data folder's
# contents into /var/lib/eris (chown -R eris:eris), then systemctl restart
# eris. The TLS key moves with it, so join links keep working.
set -euo pipefail
NAME="${1:?usage: vps-setup.sh NAME [MAX_STORAGE_GB] [MAX_FILE_MB]}"
GB="${2:-25}"
MB="${3:-250}"
REPO=freethought78/Eris
[ "$(id -u)" = 0 ] || { echo "run it as root (sudo)" >&2; exit 1; }
[[ "$GB" =~ ^[0-9]+$ && "$MB" =~ ^[0-9]+$ ]] || { echo "the limits are whole numbers" >&2; exit 1; }

echo "== packages"
export DEBIAN_FRONTEND=noninteractive
apt-get update -qq
apt-get install -y -qq curl ufw unattended-upgrades sqlite3 ca-certificates >/dev/null

echo "== the eris user and folders"
id eris >/dev/null 2>&1 || useradd --system --home-dir /var/lib/eris --shell /usr/sbin/nologin eris
install -d -o eris -g eris -m 0750 /var/lib/eris /opt/eris
install -d -o eris -g eris -m 0750 /var/backups/eris
install -d -o root -g root -m 0755 /etc/eris

echo "== the newest eris-server and LiveKit"
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
base="https://github.com/$REPO/releases/latest/download"
for f in eris-server-linux-amd64 livekit-server-linux-amd64 SHA256SUMS; do
  curl -fsSL -o "$tmp/$f" "$base/$f"
done
(cd "$tmp" && grep -E ' (eris-server|livekit-server)-linux-amd64$' SHA256SUMS | sha256sum -c --quiet) || { echo "the downloads don't match SHA256SUMS" >&2; exit 1; }
install -o eris -g eris -m 0755 "$tmp/eris-server-linux-amd64" /opt/eris/eris-server
install -o eris -g eris -m 0755 "$tmp/livekit-server-linux-amd64" /opt/eris/livekit-server
echo "   $(/opt/eris/eris-server -version)"

echo "== limits: files up to $GB GB in total, $MB MB each"
printf '{"max_storage_gb": %s, "max_file_mb": %s}\n' "$GB" "$MB" > /etc/eris/limits.json
chmod 0644 /etc/eris/limits.json

echo "== the service"
cat > /etc/systemd/system/eris.service <<EOF
[Unit]
Description=Eris server
After=network-online.target
Wants=network-online.target

[Service]
User=eris
Group=eris
ExecStart=/opt/eris/eris-server -data /var/lib/eris -public $NAME -router no -limits /etc/eris/limits.json
Restart=always
RestartSec=5
NoNewPrivileges=true
ProtectSystem=strict
ProtectHome=true
PrivateTmp=true
ReadWritePaths=/var/lib/eris /opt/eris
LimitNOFILE=65536

[Install]
WantedBy=multi-user.target
EOF

echo "== the nightly backup"
cat > /opt/eris/backup.sh <<'EOF'
#!/usr/bin/env bash
# The database and the small things, kept 7 nights (tools/vps-setup.sh).
set -euo pipefail
D=/var/lib/eris
B=/var/backups/eris/$(date +%Y-%m-%d)
mkdir -p "$B"
sqlite3 "$D/eris.db" ".backup '$B/eris.db'"
tar -C "$D" -czf "$B/small.tar.gz" --ignore-failed-read settings.json livekit.json tls avatars emoji server-icon packpics 2>/dev/null || true
ls -1d /var/backups/eris/*/ | sort | head -n -7 | xargs -r rm -rf
touch "$D/backup-stamp"
EOF
chown eris:eris /opt/eris/backup.sh
chmod 0755 /opt/eris/backup.sh
cat > /etc/systemd/system/eris-backup.service <<'EOF'
[Unit]
Description=Eris nightly backup

[Service]
Type=oneshot
User=eris
ExecStart=/opt/eris/backup.sh
EOF
cat > /etc/systemd/system/eris-backup.timer <<'EOF'
[Unit]
Description=Eris nightly backup

[Timer]
OnCalendar=*-*-* 04:30:00
Persistent=true

[Install]
WantedBy=timers.target
EOF

echo "== firewall: SSH, TCP 7300, UDP 7300-7302"
ufw allow OpenSSH >/dev/null
ufw allow 7300/tcp >/dev/null
ufw allow 7300:7302/udp >/dev/null # 7302: the apps' network check
ufw --force enable >/dev/null

echo "== UDP buffers for voice"
# LiveKit carries every call on one UDP port and asks for ~5 MB of receive
# buffer; Ubuntu caps it at ~416 KB, so bursts (many talking, video) get
# dropped. A ceiling, not memory set aside. LiveKit picks it up when it starts.
printf 'net.core.rmem_max = 5000000\nnet.core.wmem_max = 5000000\n' > /etc/sysctl.d/60-eris-udp.conf
sysctl -q -p /etc/sysctl.d/60-eris-udp.conf

echo "== automatic security updates"
dpkg-reconfigure -f noninteractive unattended-upgrades >/dev/null 2>&1 || true

echo "== SSH"
keys=0
for f in /root/.ssh/authorized_keys ${SUDO_USER:+/home/$SUDO_USER/.ssh/authorized_keys}; do
  [ -s "$f" ] && keys=1
done
if [ "$keys" = 1 ]; then
  printf 'PasswordAuthentication no\nKbdInteractiveAuthentication no\n' > /etc/ssh/sshd_config.d/10-eris-keys-only.conf
  systemctl reload ssh 2>/dev/null || systemctl reload sshd 2>/dev/null || true
  echo "   password logins off (keys only)"
else
  echo "   no SSH key set up yet: password logins left ON so you aren't locked out. Add your key, then run this again."
fi

systemctl daemon-reload
systemctl enable --now eris.service eris-backup.timer >/dev/null
sleep 5
echo "== running"
systemctl --no-pager --lines=0 status eris.service | head -3
journalctl -u eris.service --no-pager -n 40 | grep -iE 'join link|owner code|voice:|limits:' || true
if [[ "$NAME" =~ ^[0-9.]+$|: ]]; then
  echo "Done. Join with the link above (it uses this machine's address)."
else
  echo "Done. Point $NAME at this machine's address ($(ip -4 route get 192.0.2.1 2>/dev/null | grep -oP 'src \K[0-9.]+' || echo 'its public IP')), then join with the link above."
fi
