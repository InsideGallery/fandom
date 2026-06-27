#!/usr/bin/env bash
set -euo pipefail

usage() {
  cat <<'USAGE'
Restore an Ackordion Wiki MongoDB dump into a scratch database.

Usage:
  scripts/restore.sh --source <file|s3://bucket/key> [--target-db <name>] [--source-db <name>]
  scripts/restore.sh --smoke [--target-db <name>]

Environment:
  MONGO_HOSTS                 Mongo host list, default 127.0.0.1:27017
  MONGO_SCHEME                Mongo URI scheme, default mongodb
  MONGO_DATABASE              Source database in the dump, default fandom
  MONGO_USER / MONGO_PASS     Optional Mongo credentials
  MONGO_AUTH_SOURCE           Auth database, default admin
  MONGO_AUTH_MECHANISM        Auth mechanism, default SCRAM-SHA-256
  MONGO_ARGS                  Extra URI query args, for example replicaSet=rs0
  RESTORE_TARGET_DATABASE     Scratch restore database, default <source>_restore_drill
  RESTORE_DROP                Drop restored collections before replay, default true
  RESTORE_ALLOW_PRODUCTION    Must be true to target MONGO_DATABASE

For s3:// sources, configure AWS_ACCESS_KEY_ID/AWS_SECRET_ACCESS_KEY or
S3_ACCESS_KEY/S3_SECRET_KEY. S3_ENDPOINT and S3_USE_SSL are honored for MinIO.
USAGE
}

die() {
  printf 'restore: %s\n' "$*" >&2
  exit 1
}

need_cmd() {
  command -v "$1" >/dev/null 2>&1 || die "missing required command: $1"
}

normalize_query_extra() {
  local extra="${1:-}"
  extra="${extra#\?}"
  extra="${extra#&}"
  printf '%s' "${extra}"
}

mongo_root_uri() {
  local scheme="${MONGO_SCHEME:-mongodb}"
  local hosts="${MONGO_HOSTS:-127.0.0.1:27017}"
  local query="authSource=${MONGO_AUTH_SOURCE:-admin}&authMechanism=${MONGO_AUTH_MECHANISM:-SCRAM-SHA-256}"
  local extra

  extra="$(normalize_query_extra "${MONGO_ARGS:-}")"
  if [[ -n "${extra}" ]]; then
    query="${query}&${extra}"
  fi

  printf '%s://%s/?%s' "${scheme}" "${hosts}" "${query}"
}

mongo_auth_args=()
build_mongo_auth_args() {
  mongo_auth_args=()
  if [[ -n "${MONGO_USER:-}" ]]; then
    mongo_auth_args+=(--username "${MONGO_USER}" --password "${MONGO_PASS:-}")
  fi
}

restore_args=()
build_restore_args() {
  local source_db="${MONGO_DATABASE:-fandom}"
  local target_db="${RESTORE_TARGET_DATABASE:-${source_db}_restore_drill}"

  [[ -n "${target_db}" ]] || die "target database cannot be empty"
  if [[ "${target_db}" == "${source_db}" && "${RESTORE_ALLOW_PRODUCTION:-false}" != "true" ]]; then
    die "refusing to restore into production database ${source_db}; set RESTORE_ALLOW_PRODUCTION=true to override"
  fi

  restore_args=(--uri "$(mongo_root_uri)" --nsFrom "${source_db}.*" --nsTo "${target_db}.*")
  if [[ "${RESTORE_DROP:-true}" == "true" ]]; then
    restore_args+=(--drop)
  fi
  restore_args+=("${mongo_auth_args[@]}")
}

s3_endpoint_url() {
  if [[ -n "${AWS_ENDPOINT_URL:-}" ]]; then
    printf '%s' "${AWS_ENDPOINT_URL}"
    return
  fi
  if [[ -z "${S3_ENDPOINT:-}" ]]; then
    return
  fi

  local scheme="http"
  if [[ "${S3_USE_SSL:-false}" == "true" ]]; then
    scheme="https"
  fi
  printf '%s://%s' "${scheme}" "${S3_ENDPOINT}"
}

aws_cp_stdout() {
  local source="$1"
  local endpoint
  endpoint="$(s3_endpoint_url)"

  export AWS_ACCESS_KEY_ID="${AWS_ACCESS_KEY_ID:-${S3_ACCESS_KEY:-}}"
  export AWS_SECRET_ACCESS_KEY="${AWS_SECRET_ACCESS_KEY:-${S3_SECRET_KEY:-}}"
  export AWS_DEFAULT_REGION="${AWS_DEFAULT_REGION:-${S3_REGION:-us-east-1}}"
  export AWS_EC2_METADATA_DISABLED=true

  if [[ -n "${endpoint}" ]]; then
    aws --endpoint-url "${endpoint}" s3 cp "${source}" -
  else
    aws s3 cp "${source}" -
  fi
}

restore_archive() {
  local source="${RESTORE_SOURCE:-}"
  [[ -n "${source}" ]] || die "RESTORE_SOURCE or --source is required"

  need_cmd mongorestore
  build_mongo_auth_args
  build_restore_args

  if [[ "${source}" == s3://* ]]; then
    need_cmd aws
    aws_cp_stdout "${source}" | mongorestore "${restore_args[@]}" --archive --gzip
    return
  fi

  [[ -f "${source}" ]] || die "dump file not found: ${source}"
  mongorestore "${restore_args[@]}" --archive="${source}" --gzip
}

mongo_eval() {
  mongosh "$(mongo_root_uri)" "${mongo_auth_args[@]}" --quiet --eval "$1"
}

smoke_archive=""
smoke_source_db=""
smoke_target_db=""
cleanup_smoke() {
  [[ -n "${smoke_archive}" ]] && rm -f "${smoke_archive}"
  if [[ "${RESTORE_KEEP_SMOKE_DATABASES:-false}" != "true" && -n "${smoke_source_db}" && -n "${smoke_target_db}" ]]; then
    mongo_eval "db.getSiblingDB('${smoke_source_db}').dropDatabase(); db.getSiblingDB('${smoke_target_db}').dropDatabase();" >/dev/null || true
  fi
}

run_smoke() {
  need_cmd mongosh
  need_cmd mongodump
  need_cmd mongorestore

  build_mongo_auth_args

  local run_id
  run_id="$(date -u +%Y%m%dT%H%M%SZ)-$$"
  smoke_source_db="fandom_restore_smoke_source_${run_id//[^A-Za-z0-9_]/_}"
  smoke_target_db="${RESTORE_TARGET_DATABASE:-fandom_restore_smoke_target_${run_id//[^A-Za-z0-9_]/_}}"
  smoke_archive="$(mktemp -t fandom-restore-smoke.XXXXXX.archive.gz)"
  trap cleanup_smoke EXIT

  mongo_eval "db.getSiblingDB('${smoke_source_db}').restore_drill.insertOne({run: '${run_id}', ok: true, created_at: new Date()})" >/dev/null
  mongodump --uri "$(mongo_root_uri)" --db "${smoke_source_db}" --archive="${smoke_archive}" --gzip "${mongo_auth_args[@]}"

  MONGO_DATABASE="${smoke_source_db}" RESTORE_TARGET_DATABASE="${smoke_target_db}" RESTORE_SOURCE="${smoke_archive}" RESTORE_DROP=true restore_archive

  local count
  count="$(mongo_eval "db.getSiblingDB('${smoke_target_db}').restore_drill.countDocuments({run: '${run_id}', ok: true})")"
  [[ "${count}" == "1" ]] || die "smoke restore count = ${count}, want 1"

  printf 'restore smoke ok: %s -> %s\n' "${smoke_source_db}" "${smoke_target_db}"
}

mode="restore"

while [[ $# -gt 0 ]]; do
  case "$1" in
    --source)
      [[ $# -ge 2 ]] || die "--source requires a value"
      RESTORE_SOURCE="$2"
      shift 2
      ;;
    --target-db)
      [[ $# -ge 2 ]] || die "--target-db requires a value"
      RESTORE_TARGET_DATABASE="$2"
      shift 2
      ;;
    --source-db)
      [[ $# -ge 2 ]] || die "--source-db requires a value"
      MONGO_DATABASE="$2"
      shift 2
      ;;
    --drop)
      RESTORE_DROP=true
      shift
      ;;
    --no-drop)
      RESTORE_DROP=false
      shift
      ;;
    --smoke)
      mode="smoke"
      shift
      ;;
    -h|--help)
      usage
      exit 0
      ;;
    *)
      die "unknown argument: $1"
      ;;
  esac
done

case "${mode}" in
  restore)
    restore_archive
    ;;
  smoke)
    run_smoke
    ;;
  *)
    die "unknown mode: ${mode}"
    ;;
esac
