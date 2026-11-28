#!/usr/bin/env bash
set -euo pipefail
project="$(cd "$(dirname "$0")/.." && pwd)"
cd "$project"
output="$project/bin/pages"
npm run build --prefix frontend -- --mode offline --outDir "$output" --emptyOutDir
GOOS=js GOARCH=wasm CGO_ENABLED=0 go build -trimpath -ldflags='-s -w' -o "$output/catalog.wasm" ./cmd/browser
go_root="$(go env GOROOT)"
cp "$go_root/lib/wasm/wasm_exec.js" "$output/"
mkdir "$output/licenses"
cp LICENSE "$output/licenses/shoal-catalog.txt"
cp "$go_root/LICENSE" "$output/licenses/go.txt"
for dependency in react react-dom scheduler; do
  cp "frontend/node_modules/$dependency/LICENSE" "$output/licenses/$dependency.txt"
done
GOOS=js GOARCH=wasm CGO_ENABLED=0 go list -deps -f '{{with .Module}}{{if not .Main}}{{.Path}} {{.Dir}}{{end}}{{end}}' ./cmd/browser |
  sort -u |
  while read -r module directory; do
    if [[ -n "$module" ]]; then
      cp "$directory/LICENSE" "$output/licenses/${module//\//_}.txt"
    fi
  done
cp frontend/offline/{worker,filesystem}.js "$output/"
node frontend/offline/cache-manifest.mjs "$output"
touch "$output/.nojekyll"
