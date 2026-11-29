#!/usr/bin/env bash
# Creates a LOCAL, self-signed code-signing identity named "Snag Dev" so TCC
# remembers Screen Recording permission across rebuilds. This trusts a new
# root certificate in your login keychain — review before running.
set -euo pipefail
cd "$(dirname "$0")/.."
NAME="${SNAG_SIGN_NAME:-Snag Dev}"
: "${SNAG_SIGN_PASS:?set SNAG_SIGN_PASS to a strong password (no default is provided)}"
PASS="$SNAG_SIGN_PASS"
KEY=build/darwin/local-dev.key
CRT=build/darwin/local-dev.crt
P12=build/darwin/local-dev.p12

openssl req -x509 -newkey rsa:2048 -days 3650 -passout "pass:$PASS" \
  -keyout "$KEY" -out "$CRT" -subj "/CN=$NAME" \
  -addext "keyUsage=critical,digitalSignature" \
  -addext "extendedKeyUsage=codeSigning"
chmod 600 "$KEY"
openssl pkcs12 -export -inkey "$KEY" -in "$CRT" -out "$P12" \
  -name "$NAME" -passin "pass:$PASS" -passout "pass:$PASS"
# Import prompts for the password instead of exposing it in argv, and no root
# certificate is added to the user's trust store.
security import "$P12" -k "$HOME/Library/Keychains/login.keychain-db" \
  -T /usr/bin/codesign

echo "Created '$NAME'. Now build with:"
echo "  SIGN_IDENTITY='$NAME' ./build.sh"
echo "Grant Screen Recording once to that signed build; later builds keep it."
