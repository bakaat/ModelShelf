#!/bin/sh
set -eu

PUID="${PUID:-99}"
PGID="${PGID:-100}"
UMASK="${UMASK:-022}"
DATA_PATH="${DATA_PATH:-/data}"

case "$PUID" in
  ''|*[!0-9]*)
    echo "modelshelf entrypoint: invalid PUID: $PUID" >&2
    exit 1
    ;;
esac

case "$PGID" in
  ''|*[!0-9]*)
    echo "modelshelf entrypoint: invalid PGID: $PGID" >&2
    exit 1
    ;;
esac

case "$UMASK" in
  [0-7][0-7][0-7]|0[0-7][0-7][0-7])
    ;;
  *)
    echo "modelshelf entrypoint: invalid UMASK: $UMASK (want octal 000-0777)" >&2
    exit 1
    ;;
esac

umask "$UMASK"

# Only DATA_PATH is writable; MOUNT_BASE is never modified or chowned.
mkdir -p -- "$DATA_PATH/thumbs"
if [ "$(id -u)" = "0" ]; then
  chown -Rh -- "$PUID:$PGID" "$DATA_PATH"
  exec su-exec "$PUID:$PGID" /usr/local/bin/modelshelf "$@"
fi

exec /usr/local/bin/modelshelf "$@"
