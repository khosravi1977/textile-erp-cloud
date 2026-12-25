#!/usr/bin/env bash
# Restore a PostgreSQL custom-format dump into an isolated temporary container.
#
# Usage:
#   bash scripts/ops/verify-postgres-restore.sh /path/to/backup.dump [image]
#
# Optional:
#   EXPECTED_COUNTS_FILE=/path/to/table-counts.txt \
#     bash scripts/ops/verify-postgres-restore.sh /path/to/backup.dump
#
# The optional counts file can be produced from a production snapshot taken at
# the same point as the dump:
#   SELECT relname || '|' || (xpath('/row/c/text()',
#     query_to_xml(format('select count(*) as c from %I.%I',
#     schemaname, relname), false, true, '')))[1]::text::bigint
#   FROM pg_stat_user_tables ORDER BY relname;
#
# The script never connects to or modifies a production database. It creates a
# temporary Docker volume/container with a random ephemeral password, restores
# into it, prints non-sensitive counts/hash only, and always removes temporary
# resources. A non-zero exit means the dump could not be restored or explicitly
# supplied counts did not match.
set -Eeuo pipefail
umask 077

dump="${1:-}"
image="${2:-postgres:16-alpine}"
if [ -z "$dump" ] || [ "$#" -gt 2 ]; then
  echo "usage: $0 <backup.dump> [postgres-image]" >&2
  exit 64
fi
for command in docker openssl sha256sum; do
  command -v "$command" >/dev/null 2>&1 || { echo "missing command: $command" >&2; exit 69; }
done
test -f "$dump" && test -r "$dump" || { echo "dump not readable: $dump" >&2; exit 66; }

suffix="$(date -u +%Y%m%dT%H%M%SZ)-$RANDOM"
name="textile-erp-restore-verify-$suffix"
volume="textile-erp-restore-verify-$suffix"
work="$(mktemp -d)"
password="$(openssl rand -hex 24)"
password_file="$work/pg-pass.env"
printf 'POSTGRES_PASSWORD=%s\n' "$password" > "$password_file"
chmod 600 "$password_file"

cleanup() {
  docker rm -f "$name" >/dev/null 2>&1 || true
  docker volume rm "$volume" >/dev/null 2>&1 || true
  rm -rf -- "$work"
}
trap cleanup EXIT

echo 'restore_drill_start=true'
docker volume create "$volume" >/dev/null
docker run -d --pull=never --name "$name" \
  --env-file "$password_file" \
  -e POSTGRES_USER=erp_restore \
  -e POSTGRES_DB=textile_erp \
  -v "$volume:/var/lib/postgresql/data" \
  --health-cmd 'pg_isready -U erp_restore -d textile_erp' \
  --health-interval 2s --health-timeout 5s --health-retries 90 \
  "$image" >/dev/null

ready=0
for _attempt in $(seq 1 120); do
  if docker exec -e PGPASSWORD="$password" "$name" \
    psql -U erp_restore -d textile_erp -Atqc 'select 1' 2>/dev/null | grep -qx 1; then
    ready=1
    break
  fi
  sleep 1
done
echo "temporary_postgres_ready=$ready"
test "$ready" -eq 1

docker cp "$dump" "$name:/tmp/restore.dump" >/dev/null
if ! docker exec "$name" pg_restore --list /tmp/restore.dump >/dev/null 2>"$work/list.err"; then
  echo "archive_readable=false"
  sed -n '1,8p' "$work/list.err"
  exit 1
fi
echo "archive_readable=true"

echo 'restore_running=true'
set +e
timeout "${RESTORE_TIMEOUT_SECONDS:-1500}" docker exec -e PGPASSWORD="$password" "$name" \
  pg_restore -U erp_restore -d textile_erp --no-owner --no-privileges --exit-on-error \
  /tmp/restore.dump >"$work/restore.out" 2>"$work/restore.err"
restore_rc=$?
set -e
echo "restore_exit=$restore_rc"
if [ "$restore_rc" -ne 0 ]; then
  echo "restore_error_lines=$(wc -l <"$work/restore.err")"
  sed -n '1,12p' "$work/restore.err" | sed -E 's/(password|token|secret)[^ ]*/\1=<redacted>/Ig'
  exit "$restore_rc"
fi

count_sql="SELECT relname || '|' || (xpath('/row/c/text()', query_to_xml(format('select count(*) as c from %I.%I', schemaname, relname), false, true, '')))[1]::text::bigint FROM pg_stat_user_tables ORDER BY relname;"
docker exec "$name" sh -ec \
  "psql -U erp_restore -d textile_erp -At -c \"$count_sql\"" \
  | LC_ALL=C sort >"$work/restored.counts"
echo "restored_table_count=$(wc -l <"$work/restored.counts")"
echo "restored_counts_sha256=$(sha256sum "$work/restored.counts" | cut -d' ' -f1)"

if [ -n "${EXPECTED_COUNTS_FILE:-}" ]; then
  test -f "$EXPECTED_COUNTS_FILE" || { echo "expected counts file missing" >&2; exit 66; }
  LC_ALL=C sort "$EXPECTED_COUNTS_FILE" >"$work/expected.counts"
  if cmp -s "$work/expected.counts" "$work/restored.counts"; then
    echo 'expected_row_counts_match=true'
  else
    echo 'expected_row_counts_match=false'
    exit 1
  fi
else
  echo 'expected_row_counts_match=NOT_PROVIDED'
fi
echo 'restore_drill_complete=true'
