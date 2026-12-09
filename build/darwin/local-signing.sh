#!/bin/bash
# Signs the app with a self-signed certificate that only exists on this Mac,
# so that macOS keeps its permissions (microphone, system audio) from one
# build to the next. See docs/RELEASING.md.
#
#   local-signing.sh create        make the certificate, once
#   local-signing.sh sign <app>    sign a bundle
set -euo pipefail
umask 077

name="Greenhouse Local Signing"
keychain="$HOME/Library/Keychains/greenhouse-signing.keychain-db"
item="Greenhouse signing keychain" # its password, in the login keychain

# Passwords go through stdin or the environment: never in the process list.

unlock() { security -i > /dev/null <<< "unlock-keychain -p $password \"$keychain\""; }

create() {
  [ ! -e "$keychain" ] || { echo "$keychain already exists" >&2; exit 1; }
  tmp=$(mktemp -d)
  trap 'rm -rf "$tmp"' EXIT
  password=$(/usr/bin/openssl rand -hex 24)
  P12=$(/usr/bin/openssl rand -hex 24)
  export P12
  cat > "$tmp/config" <<CONFIG
[req]
distinguished_name=dn
x509_extensions=ext
prompt=no
[dn]
CN=$name
[ext]
basicConstraints=critical,CA:false
keyUsage=critical,digitalSignature
extendedKeyUsage=critical,codeSigning
CONFIG
  /usr/bin/openssl req -x509 -newkey rsa:3072 -sha256 -nodes -days 3650 \
    -config "$tmp/config" -keyout "$tmp/key" -out "$tmp/cert" 2>/dev/null
  /usr/bin/openssl pkcs12 -export -inkey "$tmp/key" -in "$tmp/cert" -name "$name" -out "$tmp/identity.p12" -passout env:P12
  security -i > /dev/null <<COMMANDS
create-keychain -p $password "$keychain"
set-keychain-settings -l -u -t 300 "$keychain"
unlock-keychain -p $password "$keychain"
import "$tmp/identity.p12" -k "$keychain" -P $P12 -x -T /usr/bin/codesign
set-key-partition-list -S apple-tool:,apple: -s -k $password "$keychain"
lock-keychain "$keychain"
COMMANDS
  # Only keep a password that opens the keychain again.
  unlock || { echo "the new keychain does not open" >&2; exit 1; }
  security find-identity -p codesigning "$keychain" | grep -q "$name" || { echo "the certificate was not created" >&2; exit 1; }
  security lock-keychain "$keychain"
  security -i > /dev/null <<< "add-generic-password -U -a greenhouse -s \"$item\" -T \"\" -w $password"
  echo "Certificate created in $keychain"
}

sign() {
  [ -e "$keychain" ] || { echo "no certificate: run $0 create" >&2; exit 1; }
  # macOS asks the user here: the password is not readable without them.
  password=$(security find-generic-password -a greenhouse -s "$item" -w)
  trap 'security lock-keychain "$keychain"' EXIT
  unlock
  identity=$(security find-identity -p codesigning "$keychain" | grep -oE '[0-9A-F]{40}' | head -1)
  xattr -cr "$1"
  codesign --force --deep --keychain "$keychain" --sign "$identity" "$1"
  codesign --verify --deep --strict "$1"
  codesign --display --requirements - "$1" 2>&1 | grep -q "certificate leaf" || { echo "not signed with the certificate" >&2; exit 1; }
}

case "${1:-}" in
  create) create ;;
  sign) sign "${2:?which app?}" ;;
  *) echo "usage: $0 create | sign <app>" >&2; exit 2 ;;
esac
