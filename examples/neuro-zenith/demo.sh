#!/usr/bin/env bash
set -euo pipefail

here=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)
neuro=$(cd -- "${1:?pass a clean Neuro-Zenith c04a2e47 checkout with server dependencies}" && pwd)
binary=$(realpath -- "${2:?pass the built neuro-zenith-awis executable}")
test "$(git -C "$neuro" rev-parse HEAD)" = c04a2e47ca6d1f05c60580dd4d260be254e0d4ce
git -C "$neuro" diff --quiet HEAD -- server src
test -x "$binary"
test -x "$neuro/server/node_modules/.bin/tsx"

# Start and populate a new socket-only PostgreSQL cluster for this run.
scratch=$(mktemp -d /tmp/awis-nz.XXXXXXXX)
entry=$(mktemp -d "$neuro/server/.awis-demo.XXXXXXXX")
cleanup() {
  pg_ctl -D "$scratch/data" -m fast -w stop >/dev/null 2>&1 || true
  rm -rf -- "$scratch" "$entry"
}
trap cleanup EXIT
unset PGHOSTADDR PGSERVICE PGSERVICEFILE PGOPTIONS PGPASSWORD PGPORT
export PGHOST="$scratch" PGPORT=5432 PGUSER=awis_demo PGDATABASE=awis_demo
initdb -D "$scratch/data" -U awis_demo --auth-local=trust --auth-host=reject --no-locale > "$scratch/init.log"
if [[ -n ${AWIS_PGVECTOR_PREFIX:-} ]]; then
  prefix=$(realpath -- "$AWIS_PGVECTOR_PREFIX")
  [[ $prefix =~ ^[a-zA-Z0-9_./-]+$ ]]
  cat >> "$scratch/data/postgresql.conf" <<CONFIG
extension_control_path = '$prefix$(pg_config --sharedir):\$system'
dynamic_library_path = '$prefix$(pg_config --pkglibdir):\$libdir'
CONFIG
fi
pg_ctl -D "$scratch/data" -o "-c listen_addresses='' -c unix_socket_directories=$scratch -c port=5432" \
  -l "$scratch/postgres.log" -w start >&2
createdb awis_demo
psql -X -v ON_ERROR_STOP=1 -1 -f "$neuro/server/scripts/bootstrap-prerequisites.sql" > "$scratch/migrations.log" 2>&1 ||
  { cat "$scratch/migrations.log" >&2; exit 1; }
for migration in "$neuro"/server/migrations/*.sql; do
  psql -X -v ON_ERROR_STOP=1 -1 -f "$migration" >> "$scratch/migrations.log" 2>&1 ||
    { cat "$scratch/migrations.log" >&2; exit 1; }
done
cp -- "$here"/{operations,driver,direct,demo}.ts "$entry/"
env -i PATH="$PATH" "$neuro/server/node_modules/.bin/tsx" "$entry/demo.ts" "$scratch" "$binary"
