#!/usr/bin/env bash
# db-password.sh : run once in an app's folder on the server, before its first start (RUNBOOK step 2).
# Gives the bundled database a random password in .env instead of the example's known word, makes .env and the
# keys folder owner-only, and prints nothing secret. It changes nothing when:
#   - the app uses an external database (COMPOSE_FILE names compose.db-external.yaml; the password is in DATABASE_URL);
#   - the password in .env is already one this script made (48 hex characters);
#   - DATA_DIR/postgres already holds a database: Postgres keeps the password it was created with, so a new one in
#     .env would lock the app out. It prints how to change it inside the database instead.
set -euo pipefail
[[ -f compose.yaml && -f .env ]] || { echo "run this in an app's folder, after cp .env.example .env" >&2; exit 2; }

# the app's password variable and database role, from its compose.yaml
if grep -q 'MANDATE_PG_PASSWORD' compose.yaml; then var=MANDATE_PG_PASSWORD; else var=POSTGRES_PASSWORD; fi
role=$(sed -n 's/^ *POSTGRES_USER: *\([a-z_]*\).*/\1/p' compose.yaml | head -1)

get() { sed -n "s/^$1=//p" .env | tail -1; }
chmod 600 .env
keys=$(get KEYS_DIR); keys=${keys:-./data/keys}
[[ -d $keys ]] && chmod 700 "$keys" && find "$keys" -type f -exec chmod 600 {} +

if [[ $(get COMPOSE_FILE) == *db-external* ]]; then
  echo "external database: nothing to set here (the password is part of DATABASE_URL). .env and $keys are owner-only."
  exit 0
fi
cur=$(get "$var")
if [[ $cur =~ ^[0-9a-f]{48}$ ]]; then
  echo "$var is already a random password. .env and $keys are owner-only."
  exit 0
fi
data=$(get DATA_DIR); data=${data:-./data}
# a folder this user cannot read is Postgres's own, so it holds a database
if [[ -d $data/postgres && ( ! -r $data/postgres || -n $(ls -A "$data/postgres" 2>/dev/null) ) ]]; then
  echo "$data/postgres already holds a database, so .env is left alone. To change its password:"
  echo "  new=\$(openssl rand -hex 24)"
  echo "  docker compose exec -T <db service> psql -U $role -d $role -c \"alter role $role password '\$new'\""
  echo "  then set $var=\$new in .env and run docker compose up -d"
  exit 1
fi
new=$(openssl rand -hex 24)
if grep -q "^$var=" .env; then
  tmp=$(mktemp); awk -v k="$var" -v v="$new" 'BEGIN{FS=OFS="="} $1==k {print k "=" v; next} {print}' .env > "$tmp"
  cat "$tmp" > .env; rm -f "$tmp"
else
  printf '%s=%s\n' "$var" "$new" >> .env
fi
echo "$var set to a new random password in .env (not shown). .env and $keys are owner-only."
