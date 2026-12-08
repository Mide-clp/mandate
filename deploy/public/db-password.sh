#!/usr/bin/env bash
# db-password.sh: run it one time in the folder of an app on the server, before the first start (RUNBOOK step 2).
# It puts a random password for the bundled database in .env, in place of the known example word.
# It gives only the owner access to .env and the keys folder.
# It prints no secret.
# It changes nothing in these cases:
#   - The app uses an external database. COMPOSE_FILE names compose.db-external.yaml, and DATABASE_URL holds the password.
#   - The password in .env came from this script (48 hex characters).
#   - DATA_DIR/postgres already holds a database.
#     Postgres keeps its first password, so a new password in .env stops the app from connecting.
#     The script then tells how to change the password in the database.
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
# This user cannot read a folder that belongs to Postgres. Such a folder holds a database.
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
