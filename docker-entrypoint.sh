#!/bin/sh
set -e

# A missing host ./data directory is created by Docker as root. Fix its
# ownership before dropping privileges so the app can write program files.
if [ "$(id -u)" -eq 0 ]; then
  chown "${UID:-1000}:${GID:-1000}" /app/data 2>/dev/null || true
fi

exec su-exec "${UID:-1000}:${GID:-1000}" /app/sacrament-program "$@"
