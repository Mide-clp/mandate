#!/usr/bin/env bash
# make check's two scans over every file git would publish (tracked or not
# ignored), outside platform/ (upstream) and binary assets.
#   H21 secrets: no key-shaped values, and none of the values in the local
#       key folder (MANDATE_KEYS_DIR, default ../../.keys) appear anywhere.
#   H22 addresses: every Solana-address-shaped string is in
#       scripts/address-pins.txt.
# Prints file names only, never a matched value.
set -euo pipefail
cd "$(dirname "$0")/.."

files() {
  git ls-files -co --exclude-standard \
    | grep -v -E '^(platform/|brand/fonts/|assets/)' \
    | grep -v -E '\.(png|jpg|jpeg|gif|webp|woff2?|ttf|otf|ico|pdf)$' \
    | while read -r f; do [ -f "$f" ] && printf '%s\n' "$f"; done
}

fail=0
list=$(mktemp)
trap 'rm -f "$list"' EXIT
files > "$list"

# H21: key shapes.
patterns=(
  'CG-[A-Za-z0-9]{20,}'                      # CoinGecko key
  'AIza[0-9A-Za-z_-]{35}'                    # Google API key
  'sk-[A-Za-z0-9_-]{20,}'                    # generic secret key
  '-----BEGIN [A-Z ]*PRIVATE KEY-----'
  '[?&](api-key|api_key|apikey)=[A-Za-z0-9-]{16,}'
  '\[ *([0-9]{1,3} *, *){63}[0-9]{1,3} *\]'  # a 64-byte keypair array
)
for p in "${patterns[@]}"; do
  hits=$(tr '\n' '\0' < "$list" | xargs -0 grep -lE -e "$p" 2>/dev/null | grep -v -E '^scripts/check-scan\.sh$' || true)
  if [ -n "$hits" ]; then
    echo "H21: a key-shaped value is in:"; echo "$hits" | sed 's/^/  /'; fail=1
  fi
done

# H21: the operator's own key values (never printed).
keys_dir="${MANDATE_KEYS_DIR:-../../.keys}"
if [ -d "$keys_dir" ]; then
  for k in "$keys_dir"/*; do
    [ -f "$k" ] || continue
    v=$(tr -d ' \t\r\n' < "$k")
    [ ${#v} -ge 12 ] || continue
    hits=$(tr '\n' '\0' < "$list" | xargs -0 grep -lF -e "$v" 2>/dev/null || true)
    if [ -n "$hits" ]; then
      echo "H21: the value of $(basename "$k") is in:"; echo "$hits" | sed 's/^/  /'; fail=1
    fi
  done
fi

# H22: addresses.
pins=$(grep -v '^#' scripts/address-pins.txt | sed '/^$/d' | sort -u)
found=$(tr '\n' '\0' < "$list" | grep -zv -E '(package-lock\.json|requirements[^/]*\.txt|address-pins\.txt|\.lock|go\.sum)$' \
  | xargs -0 grep -ohE '[1-9A-HJ-NP-Za-km-z]{32,88}' 2>/dev/null | sort -u || true)
new=$(comm -23 <(echo "$found" | sed '/^$/d') <(echo "$pins"))
if [ -n "$new" ]; then
  n=$(echo "$new" | wc -l | tr -d ' ')
  echo "H22: $n address-shaped string(s) are not in scripts/address-pins.txt. Files:"
  while read -r a; do
    tr '\n' '\0' < "$list" | xargs -0 grep -lF -e "$a" 2>/dev/null | sed 's/^/  /'
  done <<< "$new" | sort -u
  fail=1
fi

if [ "$fail" -ne 0 ]; then
  echo "check-scan: FAILED"; exit 1
fi
echo "check-scan: no keys and no unreviewed addresses in $(wc -l < "$list" | tr -d ' ') files."
