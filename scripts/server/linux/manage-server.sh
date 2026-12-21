#!/usr/bin/env bash
# Cloudy Music Private Cloud Server management helper (Linux)
# Uses cloudyd-ctl for online operations (never opens a second SQLite handle while running).

set -euo pipefail

# Safely load CLOUDYD_* key=value pairs from the systemd environment file (if readable)
# without executing arbitrary shell code. Explicit caller environment variables take precedence.
load_cloudy_env_file() {
  local env_file="${CLOUDYD_ENV_FILE:-/etc/cloudy-server/cloudy-server.env}"
  if [ ! -f "${env_file}" ] || [ ! -r "${env_file}" ]; then
    return 0
  fi
  local line key val
  while IFS= read -r line || [ -n "${line}" ]; do
    line="${line%$'\r'}"
    # Trim leading/trailing whitespace
    line="${line#"${line%%[![:space:]]*}"}"
    line="${line%"${line##*[![:space:]]}"}"
    case "${line}" in
      ""|\#*) continue ;;
    esac
    if [[ "${line}" =~ ^(CLOUDYD_[A-Z0-9_]+)=(.*)$ ]]; then
      key="${BASH_REMATCH[1]}"
      val="${BASH_REMATCH[2]}"
      # Trim surrounding whitespace around value
      val="${val#"${val%%[![:space:]]*}"}"
      val="${val%"${val##*[![:space:]]}"}"
      # Strip matching single or double quotes
      if [[ "${val}" == \"*\" && "${#val}" -ge 2 ]]; then
        val="${val:1:${#val}-2}"
      elif [[ "${val}" == \'*\' && "${#val}" -ge 2 ]]; then
        val="${val:1:${#val}-2}"
      fi
      # Do not override variables already provided by the caller
      if [ -z "${!key+x}" ]; then
        printf -v "${key}" '%s' "${val}"
        export "${key}"
      fi
    fi
  done < "${env_file}"
}

load_cloudy_env_file

CLOUDYD_BIN="${CLOUDYD_BIN:-/usr/local/bin/cloudyd}"
CLOUDYD_CTL_BIN="${CLOUDYD_CTL_BIN:-/usr/local/bin/cloudyd-ctl}"
DATA_DIR="${CLOUDYD_DIR:-/var/lib/cloudy-server}"
BACKUP_KEEP="${CLOUDYD_BACKUP_KEEP:-7}"
LISTEN_ADDR="${CLOUDYD_LISTEN:-127.0.0.1:19763}"

usage() {
  cat <<'EOF'
Usage: manage-server.sh <command> [args...]

Commands:
  preflight                  Check binaries, data directory writability/space, port, and version
  status                     Query running server via cloudyd-ctl, or inspect offline database
  backup                     Trigger online hot backup via cloudyd-ctl (or offline backup if stopped)
  verify <backup.sqlite>     Verify integrity of a backup snapshot
  restore-preview <backup>   Preview restoring a backup snapshot without modifying data
  upgrade-check              Verify SHA256SUMS.txt (if present) and check safe upgrade prerequisites

Environment overrides:
  CLOUDYD_ENV_FILE     Optional env file to read CLOUDYD_* defaults from (default: /etc/cloudy-server/cloudy-server.env)
  CLOUDYD_BIN          Path to cloudyd binary (default: /usr/local/bin/cloudyd)
  CLOUDYD_CTL_BIN      Path to cloudyd-ctl binary (default: /usr/local/bin/cloudyd-ctl)
  CLOUDYD_DIR          Data directory (default: /var/lib/cloudy-server)
  CLOUDYD_LISTEN       Sync listen address for preflight check (default: 127.0.0.1:19763)
  CLOUDYD_BACKUP_KEEP  Retention count for backup command (default: 7)
EOF
}

is_running() {
  [ -f "${DATA_DIR}/control.json" ] && [ -x "${CLOUDYD_CTL_BIN}" ] && "${CLOUDYD_CTL_BIN}" -dir "${DATA_DIR}" -status >/dev/null 2>&1
}

cmd_preflight() {
  echo "=== Cloudy Server Linux Preflight ==="
  if [ ! -x "${CLOUDYD_BIN}" ]; then
    echo "ERROR: cloudyd binary not found or not executable: ${CLOUDYD_BIN}" >&2
    exit 1
  fi
  if [ ! -x "${CLOUDYD_CTL_BIN}" ]; then
    echo "WARN: cloudyd-ctl binary not found or not executable: ${CLOUDYD_CTL_BIN}" >&2
  fi
  "${CLOUDYD_BIN}" -version

  local probe_dir="${DATA_DIR}"
  while [ ! -d "${probe_dir}" ] && [ "${probe_dir}" != "/" ]; do
    probe_dir="$(dirname "${probe_dir}")"
  done
  if [ ! -d "${probe_dir}" ] || [ ! -w "${probe_dir}" ]; then
    echo "ERROR: data directory (or ancestor ${probe_dir}) is not writable: ${DATA_DIR}" >&2
    exit 1
  fi
  local probe_file
  probe_file="$(mktemp "${probe_dir}/.cloudy-probe-XXXXXX")"
  printf 'ok' > "${probe_file}"
  rm -f "${probe_file}"
  echo "Data directory writable: ${DATA_DIR}"

  local avail_kb
  avail_kb="$(df -Pk "${probe_dir}" 2>/dev/null | awk 'NR==2 {print $4}' || true)"
  if [ -z "${avail_kb}" ] || ! [[ "${avail_kb}" =~ ^[0-9]+$ ]]; then
    echo "WARN: unable to determine free disk space on ${probe_dir}" >&2
  elif [ "${avail_kb}" -lt 102400 ]; then
    echo "WARN: free disk space on ${probe_dir} is below 100 MiB (${avail_kb} KiB)" >&2
  else
    echo "Disk free space: $((avail_kb / 1024)) MiB"
  fi

  local port="${LISTEN_ADDR##*:}"
  if command -v ss >/dev/null 2>&1; then
    if ss -ltn "sport = :${port}" 2>/dev/null | grep -q ":${port}"; then
      echo "WARN: port ${port} currently has a listener (may be an already-running cloudyd)"
    else
      echo "Port ${port} appears free"
    fi
  fi
}

cmd_status() {
  if is_running; then
    echo "State: running"
    "${CLOUDYD_CTL_BIN}" -dir "${DATA_DIR}" -status
  else
    echo "State: stopped"
    if [ -f "${DATA_DIR}/server.sqlite" ]; then
      "${CLOUDYD_BIN}" -dir "${DATA_DIR}" -status
    fi
  fi
}

cmd_backup() {
  if is_running; then
    "${CLOUDYD_CTL_BIN}" -dir "${DATA_DIR}" -backup -backup-keep "${BACKUP_KEEP}"
  else
    if [ -f "${DATA_DIR}/control.json" ]; then
      echo "ERROR: control.json exists in ${DATA_DIR} but cloudyd-ctl failed; verify no cloudyd process is running before offline backup." >&2
      exit 1
    fi
    "${CLOUDYD_BIN}" -dir "${DATA_DIR}" -backup -backup-keep "${BACKUP_KEEP}"
  fi
}

cmd_verify() {
  local file="${1:-}"
  if [ -z "${file}" ] || [ ! -f "${file}" ]; then
    echo "ERROR: please provide a valid backup .sqlite file path" >&2
    exit 2
  fi
  "${CLOUDYD_BIN}" -verify-backup "${file}"
}

cmd_restore_preview() {
  local file="${1:-}"
  if [ -z "${file}" ] || [ ! -f "${file}" ]; then
    echo "ERROR: please provide a valid backup .sqlite file path" >&2
    exit 2
  fi
  "${CLOUDYD_BIN}" -dir "${DATA_DIR}" -restore "${file}"
}

cmd_upgrade_check() {
  echo "=== Cloudy Server Upgrade Check ==="
  local bin_dir
  bin_dir="$(dirname "${CLOUDYD_BIN}")"
  if [ -f "${bin_dir}/SHA256SUMS.txt" ] && command -v sha256sum >/dev/null 2>&1; then
    (cd "${bin_dir}" && sha256sum -c SHA256SUMS.txt)
  else
    echo "INFO: no SHA256SUMS.txt alongside ${CLOUDYD_BIN} (skipped manifest check)"
  fi
  "${CLOUDYD_BIN}" -version
  if is_running; then
    echo "Service is currently running. Recommended upgrade steps:"
    echo "  1. Run: $0 backup"
    echo "  2. Run: $0 verify <backup_path>"
    echo "  3. Stop service: systemctl stop cloudy-server (or ${CLOUDYD_CTL_BIN} -dir ${DATA_DIR} -stop)"
    echo "  4. Replace cloudyd and cloudyd-ctl binaries, then restart service."
  else
    echo "Service is stopped. Safe to verify backup and replace binaries."
  fi
}

cmd="${1:-}"
case "${cmd}" in
  preflight)
    cmd_preflight
    ;;
  status)
    cmd_status
    ;;
  backup)
    cmd_backup
    ;;
  verify)
    shift
    cmd_verify "${1:-}"
    ;;
  restore-preview)
    shift
    cmd_restore_preview "${1:-}"
    ;;
  upgrade-check)
    cmd_upgrade_check
    ;;
  ""|-h|--help|help)
    usage
    ;;
  *)
    echo "Unknown command: ${cmd}" >&2
    usage >&2
    exit 2
    ;;
esac
