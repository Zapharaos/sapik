#!/bin/sh
# Usage: ./deploy.sh <backend-tag> [ui-tag]   e.g. ./deploy.sh v1.2.0  or  ./deploy.sh sha-abc1234 v1.1.0
#        ./deploy.sh rollback                  puts back the tags of the previous deployment (code only)
#        ./deploy.sh restore <dump-file>       restores the database (after a bad migration)
# Every deployment first copies the database into ./backups and records the tags it replaced.
set -eu
umask 077 # the dumps hold accounts, password hashes and tokens
cd "$(dirname "$0")"

KEEP_BACKUPS=${KEEP_BACKUPS:-20}
mkdir -p backups
chmod 700 backups

get() { sed -n "s/^$1=//p" .env | tail -n1; }
# set_tag NAME VALUE: writes NAME=VALUE in .env, removes the line when VALUE is empty
set_tag() {
  sed -i "/^$1=/d" .env
  if [ -n "$2" ]; then echo "$1=$2" >> .env; fi
}

# The data belongs to the container's user: read and write it from a container
in_data() { docker run --rm -i -v "$PWD/data:/data" -w /data alpine:3 sh -c "$1"; }

# Only the database: migrations never touch the pictures, which the nightly backup covers
dump() {
  # Assigned first: if docker itself fails, stop here instead of deploying without a dump
  found=$(in_data 'if [ -f sapik.db ]; then echo yes; fi')
  [ -n "$found" ] || { echo "==> No database yet, nothing to dump"; return 0; }
  file="backups/sapik-$(date +%Y%m%d-%H%M%S)-$(get SAPIK_TAG).tar.gz"
  echo "==> Copy of the database to $file"
  # Stopped, so that the file and its write-ahead log are consistent
  docker compose stop backend
  in_data 'tar -czf - sapik.db*' > "$file.tmp" ||
    { rm -f "$file.tmp"; docker compose start backend || true; echo "The dump failed: nothing was deployed" >&2; exit 1; }
  mv "$file.tmp" "$file"
  ls -1t backups/*.tar.gz | tail -n +"$((KEEP_BACKUPS + 1))" | xargs -r rm --
}

up() {
  echo "==> Restart, the backend migrates on start (waits for the healthchecks)"
  docker compose up -d --wait --wait-timeout 180
  docker compose ps
}

case "${1:-}" in
  rollback)
    [ -f .previous-tags ] || { echo "No previous deployment recorded"; exit 1; }
    . ./.previous-tags
    echo "==> Rollback to backend=$SAPIK_TAG_PREV ui=${SAPIK_UI_TAG_PREV:-$SAPIK_TAG_PREV}"
    echo "    (if the bad version ran a migration, restore the dump taken before it: ./deploy.sh restore backups/<file>)"
    set_tag SAPIK_TAG "$SAPIK_TAG_PREV"
    set_tag SAPIK_UI_TAG "$SAPIK_UI_TAG_PREV"
    docker compose pull
    up
    ;;
  restore)
    file=${2:?dump file}
    tar -tzf "$file" sapik.db > /dev/null # a cut dump must not replace the database
    echo "==> Stop the app and restore $file"
    docker compose stop
    in_data 'rm -f sapik.db* && tar -xzf -' < "$file"
    up
    ;;
  ""|-h|--help)
    sed -n 2,5p "$0"; exit 1 ;;
  *)
    new_back=$1
    new_ui=${2:-}
    # Pulled before anything stops: a wrong tag changes nothing
    echo "==> Deploy backend=$new_back ui=${new_ui:-$new_back}"
    SAPIK_TAG=$new_back SAPIK_UI_TAG=${new_ui:-$new_back} docker compose pull
    dump
    printf 'SAPIK_TAG_PREV=%s\nSAPIK_UI_TAG_PREV=%s\n' "$(get SAPIK_TAG)" "$(get SAPIK_UI_TAG)" > .previous-tags
    set_tag SAPIK_TAG "$new_back"
    set_tag SAPIK_UI_TAG "$new_ui"
    up
    ;;
esac
