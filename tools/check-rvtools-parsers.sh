#!/usr/bin/env bash
# Usage: tools/check-rvtools-parsers.sh <virtlens-binary> <out-dir> [bundle ...]
#
# Writes the RVTools workbook (layout=rvtools) for each fixture bundle (default:
# the demo bundle and the lab bundle) and reads each with the RVTools parsers of
# the owner's vcf_migration and classic_analyser repositories. Prints one line of
# JSON per workbook and parser. Exit 0 when every parser read every workbook
# without an error; 1 when one reported an error; 2 when the check could not run.
#
# The sibling repositories are never changed: their src folder and their xlsx
# package are copied to a temporary folder and run there with vcf_migration's
# vite-node. Their node_modules is only read.
set -u

if [ "$#" -lt 2 ]; then
  echo "usage: $0 <virtlens-binary> <out-dir> [bundle ...]" >&2
  exit 2
fi
bin=$1
out=$2
shift 2
here=$(cd "$(dirname "$0")" && pwd)
root=$(dirname "$here")
if [ "$#" -eq 0 ]; then
  set -- "$root/fixtures/demo/demo.tar.gz" "$root/fixtures/lab-2026-11-21.tar.gz"
fi
projects=${PROJECTS:-$HOME/Projects}
vcf=${VCF_MIGRATION:-$projects/vcf_migration}
classic=${CLASSIC_ANALYSER:-$projects/classic_analyser}
vitenode=$vcf/node_modules/.bin/vite-node
for need in "$bin" "$vitenode" "$vcf/src/services/parser/excelParser.ts" "$classic/src/services/rvtools/parse.ts" "$vcf/node_modules/xlsx" "$classic/node_modules/xlsx"; do
  [ -e "$need" ] || { echo "check-rvtools-parsers: $need is missing" >&2; exit 2; }
done
mkdir -p "$out" || exit 2
work=$(mktemp -d) || exit 2
server=
cleanup() {
  [ -n "$server" ] && kill "$server" 2>/dev/null
  rm -rf "$work"
}
trap cleanup EXIT

for repo in vcf classic; do
  src=$vcf; [ "$repo" = classic ] && src=$classic
  mkdir -p "$work/$repo/node_modules"
  cp -R "$src/src" "$work/$repo/src"
  cp -R "$src/node_modules/xlsx" "$work/$repo/node_modules/xlsx"
  cp "$here/rvtools-parsers/vite.config.mjs" "$work/$repo/"
done
cp "$here/rvtools-parsers/vcf_migration.ts" "$work/vcf/run.ts"
cp "$here/rvtools-parsers/classic_analyser.ts" "$work/classic/run.ts"

status=0
port=18700
for bundle in "$@"; do
  [ -f "$bundle" ] || { echo "check-rvtools-parsers: no bundle at $bundle" >&2; exit 2; }
  name=$(basename "$bundle" .tar.gz)
  port=$((port + 1))
  "$bin" serve --fixture "$bundle" --port "$port" >"$work/server-$name.log" 2>&1 &
  server=$!
  file=$out/virtlens-rvtools-$name.xlsx
  ok=
  for _ in $(seq 1 50); do
    if curl -sf "http://127.0.0.1:$port/api/v1/export.xlsx?layout=rvtools" -o "$file"; then ok=1; break; fi
    sleep 0.3
  done
  kill "$server" 2>/dev/null; wait "$server" 2>/dev/null; server=
  [ -n "$ok" ] || { echo "check-rvtools-parsers: could not fetch the workbook for $name; see $work/server-$name.log" >&2; cat "$work/server-$name.log" >&2; exit 2; }
  for repo in vcf classic; do
    line=$(cd "$work/$repo" && "$vitenode" --root . --config vite.config.mjs run.ts -- "$file" 2>"$work/err.txt" | tail -n 1)
    if [ -z "$line" ]; then
      echo "check-rvtools-parsers: $repo printed nothing for $name:" >&2
      cat "$work/err.txt" >&2
      exit 2
    fi
    echo "{\"bundle\":\"$name\",\"result\":$line}"
    case $line in *'"success":true'*) ;; *) status=1 ;; esac
  done
done
exit $status
