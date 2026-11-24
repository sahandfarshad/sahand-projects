#!/usr/bin/env bash
# Sahand's Projects (پروژه‌های سهند) installer.
#
# Works three ways, picked automatically:
#   1. Offline bundle:  tar xzf sahand-projects-offline-bundle.tar.gz && bash sahand-projects/install.sh
#   2. Clone a server:  bash <(curl -fsSL http://HOST:PORT/i/sahand-projects)
#   3. GitHub:          bash <(curl -fsSL https://github.com/sahandfarshad/sahand-projects/releases/latest/download/install.sh)
#
# It asks for a port (a free one is suggested), installs the binary, the
# service and the content, creates a secret admin path and password, then
# opens the SSH menu (`sp`).
set -euo pipefail

SRC_BASE="${SRC_BASE:-__SRC_BASE__}" # set by the server that serves this script
case "$SRC_BASE" in __SRC_BASE*) SRC_BASE="" ;; esac
REPO="sahandfarshad/sahand-projects"
BIN_DIR="${SP_BIN_DIR:-/usr/local/bin}"
BIN="$BIN_DIR/sahand-projects"
export SP_DIR="${SP_DIR:-/var/lib/sahand-projects}"
UNIT=/etc/systemd/system/sahand-projects.service

gold=$'\033[38;5;179m'; dim=$'\033[2m'; red=$'\033[31m'; rst=$'\033[0m'
say() { printf '  %s\n' "$*"; }
die() { printf '  %sError:%s %s\n' "$red" "$rst" "$*" >&2; exit 1; }

[ "$(id -u)" -eq 0 ] || [ "${SP_ALLOW_NONROOT:-}" = 1 ] || die "run as root (sudo -i)"
case "$(uname -m)" in
  x86_64|amd64) ARCH=amd64; OTHER=arm64 ;;
  aarch64|arm64) ARCH=arm64; OTHER=amd64 ;;
  *) die "unsupported architecture: $(uname -m)" ;;
esac
command -v sha256sum >/dev/null || die "sha256sum is missing (coreutils)"

HERE=""
if [ -n "${BASH_SOURCE[0]:-}" ] && [ -f "${BASH_SOURCE[0]}" ]; then
  HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
fi

if [ -n "$SRC_BASE" ]; then MODE=clone
elif [ -n "$HERE" ] && [ -f "$HERE/sahand-projects-linux-$ARCH" ]; then MODE=bundle
else MODE=github; fi

TTY=""
if [ -t 0 ]; then TTY=/dev/stdin; elif [ -r /dev/tty ] && (exec </dev/tty) 2>/dev/null; then TTY=/dev/tty; fi
ask() { # ask "question" default -> REPLY
  REPLY=""
  if [ -n "$TTY" ]; then read -r -p "  $1 [$2]: " REPLY <"$TTY" || true; fi
  REPLY="${REPLY:-$2}"
}

echo
printf '  %s✦ Sahand'"'"'s Projects%s  %s\n' "$gold" "$rst" "${dim}installer · $MODE · linux-$ARCH${rst}"
echo

TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT

fetch() { # url dest [progress]
  if [ -n "${3:-}" ] && [ -t 2 ]; then
    curl -fL --retry 2 --connect-timeout 15 --progress-bar -o "$2" "$1"
  else
    curl -fsSL --retry 2 --connect-timeout 15 -o "$2" "$1"
  fi
}

# ---- 1. binaries ------------------------------------------------------------
case "$MODE" in
  bundle)
    say "Installing from the offline bundle in $HERE"
    cp "$HERE/SHA256SUMS" "$TMP/SHA256SUMS"
    for a in "$ARCH" "$OTHER"; do
      [ -f "$HERE/sahand-projects-linux-$a" ] && cp "$HERE/sahand-projects-linux-$a" "$TMP/"
    done ;;
  clone)
    say "Copying from $SRC_BASE"
    fetch "$SRC_BASE/dl/SHA256SUMS" "$TMP/SHA256SUMS"
    fetch "$SRC_BASE/dl/sahand-projects-linux-$ARCH" "$TMP/sahand-projects-linux-$ARCH" progress
    grep -q " sahand-projects-linux-$OTHER\$" "$TMP/SHA256SUMS" &&
      fetch "$SRC_BASE/dl/sahand-projects-linux-$OTHER" "$TMP/sahand-projects-linux-$OTHER" || true ;;
  github)
    GH="https://github.com/$REPO/releases/latest/download"
    say "Downloading the latest release from GitHub"
    fetch "$GH/SHA256SUMS" "$TMP/SHA256SUMS" || die "GitHub is not reachable. Use the offline bundle or another server's clone command."
    fetch "$GH/sahand-projects-linux-$ARCH" "$TMP/sahand-projects-linux-$ARCH" progress
    fetch "$GH/sahand-projects-linux-$OTHER" "$TMP/sahand-projects-linux-$OTHER" || true ;;
esac

for a in "$ARCH" "$OTHER"; do
  f="sahand-projects-linux-$a"
  [ -f "$TMP/$f" ] || continue
  (cd "$TMP" && grep " $f\$" SHA256SUMS | sha256sum -c --quiet -) || die "checksum mismatch for $f"
done
[ -f "$TMP/sahand-projects-linux-$ARCH" ] || die "no binary for linux-$ARCH"

HAVE_SYSTEMD=0
command -v systemctl >/dev/null 2>&1 && [ -d /run/systemd/system ] && HAVE_SYSTEMD=1
if [ "$HAVE_SYSTEMD" = 1 ] && systemctl is-active --quiet sahand-projects 2>/dev/null; then
  systemctl stop sahand-projects
fi

mkdir -p "$BIN_DIR" "$SP_DIR/bin"
install -m 755 "$TMP/sahand-projects-linux-$ARCH" "$BIN"
ln -sf "$BIN" "$BIN_DIR/sp"
for a in "$ARCH" "$OTHER"; do # kept so this server can serve clones of both arches
  [ -f "$TMP/sahand-projects-linux-$a" ] && install -m 755 "$TMP/sahand-projects-linux-$a" "$SP_DIR/bin/"
done
say "Installed $("$BIN" version) → $BIN  (menu: sp)"

# ---- 2. port + login ----------------------------------------------------------
FRESH=1
[ -f "$SP_DIR/config.json" ] && FRESH=0
if [ "$FRESH" = 1 ]; then
  SUG="${SP_PORT:-$("$BIN" freeport)}"
  while :; do
    ask "Port for the site (a free one is suggested)" "$SUG"
    P="$REPLY"
    if ! [[ "$P" =~ ^[0-9]+$ ]] || [ "$P" -lt 1 ] || [ "$P" -gt 65535 ]; then
      say "${red}Not a valid port.${rst}"
    elif ! "$BIN" portfree "$P"; then
      say "${red}Port $P is already in use.${rst}"
    else
      break
    fi
    [ -n "$TTY" ] || die "port $P is not usable"
    SUG="$("$BIN" freeport)"
  done
  "$BIN" init --port "$P" >/dev/null
else
  say "Existing installation found in $SP_DIR: settings kept."
fi

# ---- 3. content ---------------------------------------------------------------
IMPORT=1
if [ "$FRESH" = 0 ] && [ -f "$SP_DIR/content.json" ]; then
  ask "Replace this server's apps and files with the new content? (y/N)" "n"
  case "$REPLY" in y|Y|yes) IMPORT=1 ;; *) IMPORT=0 ;; esac
fi
if [ "$IMPORT" = 1 ]; then
  case "$MODE" in
    bundle) if [ -d "$HERE/content" ]; then "$BIN" import "$HERE/content"; else say "Bundle has no content/ folder; starting empty."; fi ;;
    clone)  "$BIN" import "$SRC_BASE" || say "${red}Could not copy the content; the site starts empty.${rst}" ;;
    github) "$BIN" seed "$SP_DIR" || say "${red}Could not fetch the starter apps; add them from the admin page.${rst}" ;;
  esac
fi

# ---- 4. service ---------------------------------------------------------------
PORT="$(sed -n 's/.*"port": *\([0-9]*\).*/\1/p' "$SP_DIR/config.json" | head -n1)"
if [ "$HAVE_SYSTEMD" = 1 ]; then
  cat >"$UNIT" <<UNITEOF
[Unit]
Description=Sahand's Projects (software portal)
After=network-online.target
Wants=network-online.target

[Service]
ExecStart=$BIN serve
Environment=SP_DIR=$SP_DIR
Restart=on-failure
RestartSec=3
LimitNOFILE=65535

[Install]
WantedBy=multi-user.target
UNITEOF
  systemctl daemon-reload
  systemctl enable sahand-projects >/dev/null 2>&1
  systemctl restart sahand-projects
  sleep 1
  systemctl is-active --quiet sahand-projects || say "${red}The service did not start: journalctl -u sahand-projects${rst}"
else
  say "No systemd here: start it with  SP_DIR=$SP_DIR $BIN serve"
fi
if command -v ufw >/dev/null 2>&1 && ufw status 2>/dev/null | grep -q "Status: active"; then
  ufw allow "$PORT/tcp" >/dev/null && say "Firewall (ufw): port $PORT opened."
fi

"$BIN" info
if [ -n "$TTY" ] && [ "${SP_NO_MENU:-}" != 1 ]; then
  ask "Open the menu now? (Y/n)" "y"
  case "$REPLY" in n|N|no) ;; *) "$BIN" menu <"$TTY" || true ;; esac
fi
