#!/usr/bin/env bash
set -euo pipefail

# ==============================================================================
# Skrip Restore Terintegrasi smpn29-portal-api (Dokumen Lokal + PostgreSQL)
#
# Penggunaan:
#   ./scripts/backup/restore.sh [--storage storage-YYYYMMDD-HHMMSS.tar.gz] \
#                               [--db db-YYYYMMDD-HHMMSS.sql.gz] \
#                               [--volume smpn29_ops_private_storage] \
#                               [--yes]
#
# Variabel Environment:
#   STORAGE_VOLUME  Nama Docker volume dokumen lokal (default: smpn29_ops_private_storage)
#   DATABASE_URL    Connection string PostgreSQL (opsional)
#   PG_CONTAINER    Nama container PostgreSQL untuk mode docker exec (opsional)
#   PG_USER         User PostgreSQL saat memakai PG_CONTAINER (default: postgres)
#   PG_DB           Nama database saat memakai PG_CONTAINER (default: smpn29_portal)
#   DOCKER_NETWORK  Network Docker opsional bila psql berjalan via container (opsional)
# ==============================================================================

STORAGE_VOLUME="${STORAGE_VOLUME:-smpn29_ops_private_storage}"
PG_USER="${PG_USER:-postgres}"
PG_DB="${PG_DB:-smpn29_portal}"
STORAGE_ARCHIVE=""
DB_ARCHIVE=""
ASSUME_YES="false"

log() {
  echo "[$(date '+%Y-%m-%d %H:%M:%S')] $*"
}

usage() {
  sed -n '4,18p' "$0"
  exit 1
}

while [[ $# -gt 0 ]]; do
  case "$1" in
    --storage)
      STORAGE_ARCHIVE="${2:-}"
      shift 2
      ;;
    --db)
      DB_ARCHIVE="${2:-}"
      shift 2
      ;;
    --volume)
      STORAGE_VOLUME="${2:-}"
      shift 2
      ;;
    --yes)
      ASSUME_YES="true"
      shift
      ;;
    -h|--help)
      usage
      ;;
    *)
      log "ERROR: argumen tidak dikenal: $1" >&2
      usage
      ;;
  esac
done

if [[ -z "${STORAGE_ARCHIVE}" && -z "${DB_ARCHIVE}" ]]; then
  log "ERROR: tentukan minimal --storage <file> atau --db <file>." >&2
  usage
fi

if [[ -n "${STORAGE_ARCHIVE}" && ! -f "${STORAGE_ARCHIVE}" ]]; then
  log "ERROR: file arsip storage tidak ditemukan: ${STORAGE_ARCHIVE}" >&2
  exit 1
fi

if [[ -n "${DB_ARCHIVE}" && ! -f "${DB_ARCHIVE}" ]]; then
  log "ERROR: file backup database tidak ditemukan: ${DB_ARCHIVE}" >&2
  exit 1
fi

# Konfirmasi keamanan agar tidak menimpa produksi secara tidak sengaja
echo "=================================================================="
echo "PERINGATAN: Operasi RESTORE akan MENIMPA data yang sedang ada!"
[[ -n "${STORAGE_ARCHIVE}" ]] && echo "  - Storage Archive : ${STORAGE_ARCHIVE} -> volume '${STORAGE_VOLUME}'"
[[ -n "${DB_ARCHIVE}" ]] && echo "  - Database Dump   : ${DB_ARCHIVE} -> PostgreSQL (${PG_CONTAINER:-DATABASE_URL})"
echo "=================================================================="

if [[ "${ASSUME_YES}" != "true" ]]; then
  read -r -p "Ketik 'RESTORE' untuk melanjutkan: " CONFIRM
  if [[ "${CONFIRM}" != "RESTORE" ]]; then
    log "Restore dibatalkan oleh pengguna."
    exit 0
  fi
fi

# 1. Restore volume dokumen lokal
if [[ -n "${STORAGE_ARCHIVE}" ]]; then
  if ! command -v docker >/dev/null 2>&1; then
    log "ERROR: perintah 'docker' tidak ditemukan di PATH." >&2
    exit 1
  fi

  ARCHIVE_DIR="$(cd "$(dirname "${STORAGE_ARCHIVE}")" && pwd)"
  ARCHIVE_BASE="$(basename "${STORAGE_ARCHIVE}")"

  log "Memastikan volume '${STORAGE_VOLUME}' tersedia..."
  docker volume create "${STORAGE_VOLUME}" >/dev/null

  log "Memulihkan arsip storage ke volume '${STORAGE_VOLUME}'..."
  docker run --rm \
    -v "${STORAGE_VOLUME}:/target" \
    -v "${ARCHIVE_DIR}:/backup:ro" \
    alpine:3.20 \
    sh -c "find /target -mindepth 1 -maxdepth 1 -exec rm -rf {} + && tar -xzf '/backup/${ARCHIVE_BASE}' -C /target"
  log "Restore dokumen lokal selesai."
fi

# 2. Restore database PostgreSQL
if [[ -n "${DB_ARCHIVE}" ]]; then
  log "Memulihkan database dari ${DB_ARCHIVE}..."
  if [[ -n "${DATABASE_URL:-}" ]]; then
    if command -v psql >/dev/null 2>&1; then
      gunzip -c "${DB_ARCHIVE}" | psql -v ON_ERROR_STOP=1 "${DATABASE_URL}"
    else
      net_args=()
      if [[ -n "${DOCKER_NETWORK:-}" ]]; then
        net_args=(--network "${DOCKER_NETWORK}")
      fi
      gunzip -c "${DB_ARCHIVE}" | docker run --rm -i "${net_args[@]}" postgres:16-alpine \
        psql -v ON_ERROR_STOP=1 "${DATABASE_URL}"
    fi
  elif [[ -n "${PG_CONTAINER:-}" ]]; then
    gunzip -c "${DB_ARCHIVE}" | docker exec -i "${PG_CONTAINER}" \
      psql -v ON_ERROR_STOP=1 -U "${PG_USER}" -d "${PG_DB}"
  else
    log "ERROR: wajib mengisi DATABASE_URL atau PG_CONTAINER untuk restore PostgreSQL." >&2
    exit 1
  fi
  log "Restore database selesai."
fi

log "Proses restore selesai. Disarankan restart 'smpn29-ops-svc' dan jalankan smoke test /health."
