#!/usr/bin/env bash
set -euo pipefail
version="${1:-v0.1.0}"
[[ "$version" =~ ^v[0-9]+\.[0-9]+\.[0-9]+$ ]] || { echo 'Invalid version' >&2; exit 1; }
[[ "$(id -u)" == 0 ]] || { echo 'Run as root' >&2; exit 1; }
[[ "$(uname -m)" == x86_64 ]] || { echo 'This installer requires amd64' >&2; exit 1; }
root=/opt/operagram
archive="operagram-server-$version-linux-amd64.tar.gz"
stage="operagram-server-$version-linux-amd64"
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT
url="https://github.com/ImSoheilPx/operagram-server/releases/download/$version"
curl --fail --location --retry 3 "$url/$archive" -o "$tmp/$archive"
curl --fail --location --retry 3 "$url/SHA256SUMS" -o "$tmp/SHA256SUMS"
grep "  $archive$" "$tmp/SHA256SUMS" > "$tmp/expected"
[[ "$(wc -l < "$tmp/expected")" == 1 ]]
(cd "$tmp" && sha256sum -c expected)
tar -xzf "$tmp/$archive" -C "$tmp"
test -x "$tmp/$stage/operagram-ctl"
test -f /etc/operagram/operagram.env
id operagram >/dev/null
mkdir -p "$root/bin" "$root/data"
if [[ -d "$root/source/.git" ]]; then
    runuser -u operagram -- git -C "$root/source" fetch origin "refs/tags/$version:refs/tags/$version"
    runuser -u operagram -- git -C "$root/source" checkout --detach "$version"
else
    runuser -u operagram -- git clone --depth 1 --branch "$version" https://github.com/ImSoheilPx/operagram-server.git "$root/source"
fi
systemctl stop operagram.service 2>/dev/null || true
install -m 755 "$tmp/$stage/operagram-ctl" "$root/operagram-ctl"
install -m 755 "$tmp/$stage/bin/operagram-server" "$root/bin/operagram-server"
install -m 755 "$tmp/$stage/bin/operagram-admin-panel" "$root/bin/operagram-admin-panel"
# Refresh packaged catalogs; files outside the archive remain in place.
cp -a "$tmp/$stage/data/." "$root/data/"
cp "$tmp/$stage/.env.example" "$root/.env.example"
if [[ ! -f "$root/.env" ]]; then
    install -m 600 /etc/operagram/operagram.env "$root/.env"
fi
chown -R operagram:operagram "$root"
install -m 644 "$root/source/deploy/operagram.service" /etc/systemd/system/operagram.service
systemctl daemon-reload
systemctl enable --now operagram.service
systemctl is-active --quiet operagram.service
printf 'Installed %s from ImSoheilPx/operagram-server\n' "$version"
