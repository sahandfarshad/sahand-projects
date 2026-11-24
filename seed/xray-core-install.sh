#!/usr/bin/env bash
# Xray-core installer, served by Sahand's Projects from {{BASE}}
# Installs XTLS/Xray-core in the same layout as the official XTLS/Xray-install
# script (the layout XRay One expects), with no access to GitHub:
#   /usr/local/bin/xray                 binary
#   /usr/local/share/xray/geo*.dat      geodata
#   /usr/local/etc/xray/config.json     config (created as {} only if missing)
#   /var/log/xray/                      logs
#   xray.service / xray@.service        systemd units (user: xray)
# Running it again updates the binary and geodata; the config is never touched.
set -euo pipefail
FILES="{{FILES}}"
[ "$(id -u)" -eq 0 ] || { echo "Run as root"; exit 1; }
case "$(uname -m)" in
  x86_64|amd64) ZIP=Xray-linux-64.zip ;;
  aarch64|arm64) ZIP=Xray-linux-arm64-v8a.zip ;;
  *) echo "Unsupported architecture: $(uname -m)"; exit 1 ;;
esac

TMP=$(mktemp -d)
trap 'rm -rf "$TMP"' EXIT
echo "Downloading $ZIP from $FILES …"
curl -fL --progress-bar "$FILES/$ZIP" -o "$TMP/$ZIP"
curl -fsSL "$FILES/SHA256SUMS" -o "$TMP/SHA256SUMS"
(cd "$TMP" && grep " $ZIP\$" SHA256SUMS | sha256sum -c --quiet -) || { echo "Checksum mismatch"; exit 1; }

mkdir -p "$TMP/x"
if command -v unzip >/dev/null 2>&1; then
  unzip -oq "$TMP/$ZIP" -d "$TMP/x"
elif command -v python3 >/dev/null 2>&1; then
  python3 -m zipfile -e "$TMP/$ZIP" "$TMP/x"
elif command -v busybox >/dev/null 2>&1; then
  busybox unzip -oq "$TMP/$ZIP" -d "$TMP/x"
else
  echo "Need unzip, python3 or busybox to extract the archive"; exit 1
fi
[ -f "$TMP/x/xray" ] || { echo "xray binary not found in the archive"; exit 1; }

if ! id -u xray >/dev/null 2>&1; then
  if command -v systemd-sysusers >/dev/null 2>&1; then
    printf 'u xray - "Xray" /var/empty\n' | systemd-sysusers - >/dev/null
  else
    useradd --system --no-create-home --home-dir /var/empty --shell /usr/sbin/nologin xray
  fi
fi

WAS_ACTIVE=0
systemctl is-active --quiet xray 2>/dev/null && WAS_ACTIVE=1

install -m 755 -o 0 -g 0 "$TMP/x/xray" /usr/local/bin/xray
install -d -m 755 -o xray -g xray /usr/local/share/xray
for f in geoip.dat geosite.dat; do
  [ -f "$TMP/x/$f" ] && install -m 644 -o xray -g xray "$TMP/x/$f" "/usr/local/share/xray/$f"
done
if [ ! -d /usr/local/etc/xray ]; then
  install -d -m 750 -o 0 -g xray /usr/local/etc/xray
fi
if [ ! -f /usr/local/etc/xray/config.json ]; then
  install -m 640 -o 0 -g xray /dev/null /usr/local/etc/xray/config.json
  echo '{}' > /usr/local/etc/xray/config.json
fi
install -d -m 700 -o xray -g xray /var/log/xray

unit() { # $1 = config argument
cat <<UNIT
[Unit]
Description=Xray Service
Documentation=https://xtls.github.io/
After=network.target nss-lookup.target

[Service]
User=xray
Group=xray
CapabilityBoundingSet=CAP_NET_ADMIN CAP_NET_BIND_SERVICE CAP_NET_RAW
AmbientCapabilities=CAP_NET_ADMIN CAP_NET_BIND_SERVICE CAP_NET_RAW
NoNewPrivileges=yes
UMask=0077
ExecStart=/usr/local/bin/xray run -config $1
Restart=on-failure
RestartPreventExitStatus=23
LimitNPROC=10000
LimitNOFILE=1000000
RuntimeDirectory=$2
RuntimeDirectoryMode=0755

[Install]
WantedBy=multi-user.target
UNIT
}
if [ ! -f /etc/systemd/system/xray.service ]; then
  unit /usr/local/etc/xray/config.json xray > /etc/systemd/system/xray.service
  unit '/usr/local/etc/xray/%i.json' 'xray-%i' > /etc/systemd/system/xray@.service
  chmod 644 /etc/systemd/system/xray.service /etc/systemd/system/xray@.service
  mkdir -p /etc/systemd/system/xray.service.d /etc/systemd/system/xray@.service.d
fi

systemctl daemon-reload
systemctl enable xray >/dev/null 2>&1 || true
if [ "$WAS_ACTIVE" = 1 ] || ! systemctl is-active --quiet xray; then
  systemctl restart xray || true
fi
echo
/usr/local/bin/xray version | head -n1
echo "Xray-core is installed. Service: $(systemctl is-active xray 2>/dev/null || echo unknown)"
