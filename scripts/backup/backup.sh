#!/usr/bin/env bash
set -euo pipefail

# ==============================================================================
# Skrip Backup Terintegrasi smpn29-portal-api (Dokumen Lokal + PostgreSQL)
# Kompatibel untuk Dokploy Schedules (Cron) maupun crontab host VPS.
#
# Variabel Environment:
#   STORAGE_VOLUME         Nama Docker volume dokumen lokal (default: smpn29_ops_private_storage)
#   DATABASE_URL           Connection string PostgreSQL (opsional, direkomendasikan)
#   PG_CONTAINER           Nama container PostgreSQL untuk mode docker exec (opsional)
#   PG_USER                User PostgreSQL saat memakai PG_CONTAINER (default: postgres)
#   PG_DB                  Nama database saat memakai PG_CONTAINER (default: smpn29_portal)
#   BACKUP_DIR             Direktori tujuan backup (default: /var/backups/smpn29)
#   BACKUP_RETENTION_DAYS  Masa simpan backup dalam hari (default: 14)
#   BACKUP_RSYNC_TARGET    Target rsync off-site opsional (mis. user@100.x.x.x:/srv/backups/smpn29/)
#   DOCKER_NETWORK         Network Docker opsional bila pg_dump berjalan via container (opsional)
# ==============================================================================

STORAGE_VOLUME="${STORAGE_VOLUME:-smpn29_ops_private_storage}"
BACKUP_DIR="${BACKUP_DIR:-/var/backups/smpn29}"
BACKUP_RETENTION_DAYS="${BACKUP_RETENTION_DAYS:-14}"
PG_USER="${PG_USER:-postgres}"
PG_DB="${PG_DB:-smpn29_portal}"
TIMESTAMP="$(date +%Y%m%d-%H%M%S)"

STORAGE_ARCHIVE="${BACKUP_DIR}/storage-${TIMESTAMP}.tar.gz"
DB_ARCHIVE="${BACKUP_DIR}/db-${TIMESTAMP}.sql.gz"
CHECKSUM_FILE="${BACKUP_DIR}/backup-${TIMESTAMP}.sha256"

log() {
  echo "[$(date '+%Y-%m-%d %H:%M:%S')] $*"
}

mkdir -p "${BACKUP_DIR}"
chmod 750 "${BACKUP_DIR}" 2>/dev/null || true

# 1. Validasi & arsipkan volume dokumen lokal
if ! command -v docker >/dev/null 2>&1; then
  log "ERROR: perintah 'docker' tidak ditemukan di PATH." >&2
  exit 1
fi

if ! docker volume inspect "${STORAGE_VOLUME}" >/dev/null 2>&1; then
  log "ERROR: Docker volume '${STORAGE_VOLUME}' tidak ditemukan." >&2
  exit 1
fi

log "Memulai backup volume '${STORAGE_VOLUME}' -> ${STORAGE_ARCHIVE}"
docker run --rm \
  -v "${STORAGE_VOLUME}:/source:ro" \
  -v "${BACKUP_DIR}:/backup" \
  alpine:3.20 \
  tar -czf "/backup/$(basename "${STORAGE_ARCHIVE}")" -C /source .
chmod 640 "${STORAGE_ARCHIVE}" 2>/dev/null || true
log "Backup volume selesai ($(du -h "${STORAGE_ARCHIVE}" | cut -f1))."

# 2. Backup PostgreSQL (mode DATABASE_URL langsung atau docker exec PG_CONTAINER)
log "Memulai backup PostgreSQL -> ${DB_ARCHIVE}"
if [[ -n "${DATABASE_URL:-}" ]]; then
  if command -v pg_dump >/dev/null 2>&1; then
    pg_dump --no-owner --no-privileges "${DATABASE_URL}" | gzip > "${DB_ARCHIVE}"
  else
    log "pg_dump lokal tidak ditemukan, menjalankan pg_dump via container postgres:16-alpine..."
    net_args=()
    if [[ -n "${DOCKER_NETWORK:-}" ]]; then
      net_args=(--network "${DOCKER_NETWORK}")
    fi
    docker run --rm "${net_args[@]}" postgres:16-alpine \
      pg_dump --no-owner --no-privileges "${DATABASE_URL}" | gzip > "${DB_ARCHIVE}"
  fi
elif [[ -n "${PG_CONTAINER:-}" ]]; then
  docker exec "${PG_CONTAINER}" pg_dump -U "${PG_USER}" --no-owner --no-privileges "${PG_DB}" | gzip > "${DB_ARCHIVE}"
else
  log "ERROR: wajib mengisi DATABASE_URL atau PG_CONTAINER untuk backup PostgreSQL." >&2
  exit 1
fi
chmod 640 "${DB_ARCHIVE}" 2>/dev/null || true
log "Backup PostgreSQL selesai ($(du -h "${DB_ARCHIVE}" | cut -f1))."

# 3. Buat checksum SHA-256
if command -v sha256sum >/dev/null 2>&1; then
  (
    cd "${BACKUP_DIR}"
    sha256sum "$(basename "${STORAGE_ARCHIVE}")" "$(basename "${DB_ARCHIVE}")" > "$(basename "${CHECKSUM_FILE}")"
  )
  chmod 640 "${CHECKSUM_FILE}" 2>/dev/null || true
  log "Checksum tersimpan di ${CHECKSUM_FILE}."
fi

# 4. Sinkronisasi off-site opsional via rsync (mis. lewat Tailscale)
if [[ -n "${BACKUP_RSYNC_TARGET:-}" ]]; then
  if ! command -v rsync >/dev/null 2>&1; then
    log "WARNING: BACKUP_RSYNC_TARGET disetel, tetapi 'rsync' tidak tersedia. Lewati sinkronisasi off-site." >&2
  else
    log "Menyinkronkan backup ke off-site: ${BACKUP_RSYNC_TARGET}"
    rsync -az --timeout=120 \
      "${STORAGE_ARCHIVE}" \
      "${DB_ARCHIVE}" \
      ${CHECKSUM_FILE:+"${CHECKSUM_FILE}"} \
      "${BACKUP_RSYNC_TARGET}"
    log "Sinkronisasi off-site selesai."
  fi
fi

# 5. Rotasi backup lama sesuai BACKUP_RETENTION_DAYS
if [[ "${BACKUP_RETENTION_DAYS}" =~ ^[0-9]+$ ]] && [[ "${BACKUP_RETENTION_DAYS}" -gt 0 ]]; then
  log "Menghapus backup lebih lama dari ${BACKUP_RETENTION_DAYS} hari di ${BACKUP_DIR}..."
  find "${BACKUP_DIR}" -maxdepth 1 -type f \
    \( -name 'storage-*.tar.gz' -o -name 'db-*.sql.gz' -o -name 'backup-*.sha256' \) \
    -mtime +"${BACKUP_RETENTION_DAYS}" -print -delete
fi

log "Seluruh proses backup selesai dengan sukses."
