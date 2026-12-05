#!/usr/bin/env bash

# Restores the production database from its Litestream replica into
# ${WISHLIST_DB_PATH}/wishlist.sqlite, so you can run the app locally against
# prod data and confirm the backups actually restore.
#
# Needs WISHLIST_DB_PATH and the same LITESTREAM_* variables production uses.
# Set TIMESTAMP (RFC 3339, such as 2026-12-05T18:00:00Z) to restore the
# database as it was at that time instead of the latest state.

# Fail on first error
set -e

# Fail on unset variable
set -u

SCRIPT_DIR="$( cd "$(dirname "${BASH_SOURCE[0]}")" &> /dev/null && pwd)"
readonly SCRIPT_DIR
readonly CONFIG="${SCRIPT_DIR}/../litestream.yml"

missing=()
for var in WISHLIST_DB_PATH LITESTREAM_BUCKET LITESTREAM_ENDPOINT \
    LITESTREAM_ACCESS_KEY_ID LITESTREAM_SECRET_ACCESS_KEY; do
  if [[ -z "${!var:-}" ]]; then
    missing+=("${var}")
  fi
done
if (( ${#missing[@]} > 0 )); then
  echo "Missing environment variables: ${missing[*]}" >&2
  exit 1
fi

TIMESTAMP="${TIMESTAMP:-}"
readonly TIMESTAMP

readonly DB_FILE="${WISHLIST_DB_PATH}/wishlist.sqlite"
RESTORE_FILE="${WISHLIST_DB_PATH}/wishlist.sqlite.restore-$(date +%s)"
readonly RESTORE_FILE

mkdir -p "${WISHLIST_DB_PATH}"

# Echo commands
set -x

# Show what the replica holds, which also checks the credentials.
litestream generations -config "${CONFIG}" "${DB_FILE}"

restore_args=(-config "${CONFIG}" -o "${RESTORE_FILE}")
if [[ -n "${TIMESTAMP}" ]]; then
  restore_args+=(-timestamp "${TIMESTAMP}")
fi
# Restore into a scratch file first, so a failed restore never touches the
# local database.
litestream restore "${restore_args[@]}" "${DB_FILE}"

integrity="$(sqlite3 "${RESTORE_FILE}" 'PRAGMA integrity_check;')"
if [[ "${integrity}" != 'ok' ]]; then
  set +x
  echo "Restored database failed its integrity check:" >&2
  echo "${integrity}" >&2
  echo "Left it at ${RESTORE_FILE} for inspection." >&2
  exit 1
fi

# Keep the local database rather than overwriting it.
if [[ -f "${DB_FILE}" ]]; then
  backup="${DB_FILE}.bak-$(date +%Y%m%dT%H%M%S)"
  mv "${DB_FILE}" "${backup}"
  for suffix in -wal -shm; do
    if [[ -f "${DB_FILE}${suffix}" ]]; then
      mv "${DB_FILE}${suffix}" "${backup}${suffix}"
    fi
  done
fi
mv "${RESTORE_FILE}" "${DB_FILE}"

sqlite3 -header -column "${DB_FILE}" "
  SELECT
    (SELECT COUNT(*) FROM admin) AS admins,
    (SELECT COUNT(*) FROM household) AS households,
    (SELECT COUNT(*) FROM household_member) AS members,
    (SELECT COUNT(*) FROM wishlist_item) AS items,
    (SELECT COUNT(*) FROM claim) AS claims,
    (SELECT COUNT(*) FROM session) AS sessions;"

set +x
echo "Restored production database to ${DB_FILE}"
if [[ -n "${backup:-}" ]]; then
  echo "Previous local database moved to ${backup}"
fi
