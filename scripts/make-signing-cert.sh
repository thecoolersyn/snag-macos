#!/usr/bin/env bash
# Creates a LOCAL, self-signed code-signing identity named "Snag Dev" so TCC
# remembers Screen Recording permission across rebuilds. This trusts a new
# root certificate in your login keychain — review before running.
set -euo pipefail
cd "$(dirname "$0")/.."
NAME="${SNAG_SIGN_NAME:-Snag Dev}"
PASS="${SNAG_SIGN_PASS:-snag-local-dev}"
KEY=build/darwin/local-dev.key
CRT=build/darwin/local-dev.crt
P12=build/darwin/local-dev.p12

openssl req -x509 -newkey rsa:2048 -nodes -days 3650 \
  -keyout "$KEY" -out "$CRT" -subj "/CN=$NAME" \
  -addext "keyUsage=critical,digitalSignature" \
  -addext "extendedKeyUsage=codeSigning"
openssl pkcs12 -export -inkey "$KEY" -in "$CRT" -out "$P12" \
  -name "$NAME" -passout "pass:$PASS"
security import "$P12" -k "$HOME/Library/Keychains/login.keychain-db" \
  -P "$PASS" -T /usr/bin/codesign
security add-trusted-cert -d -r trustRoot \
  -k "$HOME/Library/Keychains/login.keychain-db" "$CRT"

echo "Created '$NAME'. Now build with:"
echo "  SIGN_IDENTITY='$NAME' ./build.sh"
echo "Grant Screen Recording once to that signed build; later builds keep it."
