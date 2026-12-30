#!/bin/sh
# Starts as root only to hand the volumes to the sapik user (older versions wrote them as root), then drops to it.
set -e
if [ "$(id -u)" = 0 ]; then
  # A file system that refuses this may still be writable: the app says so if it is not
  find data logs ! -user sapik -exec chown sapik:sapik {} + || true
  chmod 700 data || true
  exec su-exec sapik "$@"
fi
exec "$@"
