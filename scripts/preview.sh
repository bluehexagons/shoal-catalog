#!/usr/bin/env bash
set -euo pipefail
project_dir="$(cd "$(dirname "$0")/.." && pwd)"
preview_dir="${XDG_DATA_HOME:-$HOME/.local/share}/shoal-catalog-dev"
mkdir -p "$preview_dir/data"
chmod 700 "$preview_dir" "$preview_dir/data"
if [ ! -s "$preview_dir/bootstrap-token" ]; then
  umask 077
  openssl rand -hex 32 > "$preview_dir/bootstrap-token"
fi
export DATA_DIR="$preview_dir/data"
export BOOTSTRAP_TOKEN_FILE="$preview_dir/bootstrap-token"
export WEB_DIR="$project_dir/frontend/dist"
export TRUST_PROXY=loopback
export LISTEN_ADDR="$1:$2"
exec "$project_dir/bin/shoal-catalog"
