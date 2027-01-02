# Embedded by the desktop. Arguments are fixed by the app; stdin is the
# pinned release archive. Never source an existing server-side installer.
set -eu
umask 077
export PATH=/usr/sbin:/usr/bin:/sbin:/bin LC_ALL=C
report() { printf '1S-PANEL %s\n' "$1"; }
stop() { report "$1"; exit 0; }

[[ $(uname -s) == Linux ]] || stop unsupported
case "$(uname -m)" in
    x86_64|amd64|x64) cpu=amd64 ;;
    aarch64|arm64|armv8*) cpu=arm64 ;;
    i[3-6]86|x86) cpu=386 ;;
    armv7*|arm) cpu=armv7 ;;
    armv6*) cpu=armv6 ;;
    armv5*) cpu=armv5 ;;
    s390x) cpu=s390x ;;
    *) stop unsupported ;;
esac

existing() {
    # An inactive, customised or partially installed service must not be
    # treated as a fresh server. Never start, update or repair it here.
    if [[ -x /usr/local/s-ui/sui ]] || systemctl cat s-ui.service >/dev/null 2>&1; then
        if systemctl is-active --quiet s-ui.service; then stop existing; fi
        stop stopped
    fi
    for path in /usr/local/s-ui /usr/bin/s-ui /etc/default/1s-ui-agent \
        /etc/systemd/system/s-ui{,-agent}.service{,.d} /etc/nginx/sites-enabled/s-ui-frontend.conf; do
        if [[ -e "$path" || -L "$path" ]]; then stop conflict; fi
    done
    if systemctl cat s-ui-agent.service >/dev/null 2>&1; then stop conflict; fi
}
existing
[[ $EUID == 0 ]] || stop permission
[[ -d /run/systemd/system ]] && command -v systemctl >/dev/null || stop systemd
for tool in tar xz curl sha256sum awk grep flock mktemp gzip; do
    command -v "$tool" >/dev/null || stop "missing-$tool"
done
if ! command -v sqlite3 >/dev/null && ! python3 -c 'import sqlite3' >/dev/null 2>&1; then stop sqlite; fi
tcp=(/proc/net/tcp)
[[ ! -r /proc/net/tcp6 ]] || tcp+=(/proc/net/tcp6)
if awk '$4=="0A" && $2 ~ /:(082F|0830)$/ {busy=1} END {exit !busy}' "${tcp[@]}"; then stop ports; fi
[[ $(df -Pk /usr/local | awk 'NR==2 {print $4}') -ge 524288 ]] || stop space
if [[ $1 == inspect ]]; then stop "arch-$cpu"; fi
[[ $1 == apply && $cpu == "$2" && $3 =~ ^[0-9a-f]{64}$ ]] || stop unsupported
sub_mode="${4:-local}"
tune_mode="${5:-off}"
[[ $sub_mode == local || $sub_mode == public ]] || stop unsupported
case "$tune_mode" in off|bbr|tcp|quic|balanced|adaptive) ;; *) stop unsupported ;; esac
exec 8>>/run/1s-ui-desktop-install.lock
flock -n 8 || stop busy
existing
dir=$(mktemp -d /usr/local/.1s-ssh.XXXXXXXX)
trap 'rm -rf -- "$dir"' EXIT
cd "$dir"
report upload
cat >panel.run
report verify
printf '%s  panel.run\n' "$3" | sha256sum -c - >/dev/null || stop integrity
bash panel.run --offline --client --check >check.log 2>&1 || stop preflight
existing
report install
# Hold the unit until both listener settings have been initialised. Even a
# reboot between extraction and setup must not expose an unclaimed admin.
guard=/etc/systemd/system/s-ui.service.d/90-ssh-setup.conf
mkdir -m 0755 /etc/systemd/system/s-ui.service.d || stop conflict
printf '[Unit]\nConditionPathExists=/usr/local/s-ui/db/.ssh-ready\n' >"$guard"
if ! bash panel.run --offline --client --yes --no-start >install.log 2>&1; then
    if [[ ! -e /etc/systemd/system/s-ui.service ]]; then rm -f "$guard"; rmdir /etc/systemd/system/s-ui.service.d 2>/dev/null || true; fi
    stop install-failed
fi
report start
cd /usr/local/s-ui
[[ ! -e db/s-ui.db && ! -L db/s-ui.db ]] || stop conflict
./sui setting -listen 127.0.0.1 >"$dir/setup.log" 2>&1 || stop configure
[[ -s db/s-ui.db ]] || stop configure
sub_listen="127.0.0.1"
if [[ $sub_mode == public ]]; then sub_listen=""; fi
sql="INSERT INTO settings(key,value) SELECT 'subListen','${sub_listen}' WHERE NOT EXISTS (SELECT 1 FROM settings WHERE key='subListen');
UPDATE settings SET value='127.0.0.1' WHERE key='webListen';
UPDATE settings SET value='${sub_listen}' WHERE key='subListen';"
if command -v sqlite3 >/dev/null; then
    sqlite3 -bail db/s-ui.db "$sql" || stop configure
else
    python3 -c 'import sqlite3,sys
with sqlite3.connect("db/s-ui.db") as db:
    db.executescript(sys.argv[1])' "$sql" || stop configure
fi
./sui setting -show >"$dir/listen" 2>&1 || stop configure
grep -Eq 'Panel IP:[[:space:]]+127\.0\.0\.1$' "$dir/listen" || stop configure
if [[ $sub_mode == local ]]; then
    grep -Eq 'Sub IP:[[:space:]]+127\.0\.0\.1$' "$dir/listen" || stop configure
fi
rm -f "$guard"
systemctl daemon-reload
systemctl enable --now s-ui.service >/dev/null 2>&1 || stop start-failed
for n in {1..20}; do
    if curl -qfsS --noproxy '*' --connect-timeout 1 --max-time 2 \
       http://127.0.0.1:2095/.well-known/1s-ui/config.js 2>/dev/null | grep -q 'window.__SUI_CONFIG__'; then
        sleep 2
        if systemctl is-active --quiet s-ui; then
            if [[ $tune_mode != off ]]; then
                report tune
                ./sui tune once "$tune_mode" --yes >"$dir/tune.log" 2>&1 || true
            fi
            stop ready
        fi
    fi
    sleep 1
done
stop health
