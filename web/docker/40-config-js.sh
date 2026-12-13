#!/bin/sh
set -eu

OUT="${CONFIG_JS_PATH:-/usr/share/nginx/html/config.js}"
RAW="${API_URL:-}"

# Escape backslashes, double quotes, CR/LF and "<" for safe JS string literal embedding.
ESCAPED=$(printf '%s' "$RAW" | tr -d '\r\n' | sed -e 's/\\/\\\\/g' -e 's/"/\\"/g' -e 's/</\\u003c/g')
printf 'window.__CONFIG__={"apiUrl":"%s"};\n' "$ESCAPED" > "$OUT"
