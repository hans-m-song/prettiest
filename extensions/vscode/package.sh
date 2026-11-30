#!/usr/bin/env bash
set -euo pipefail

extension_dir=$(cd -- "$(dirname -- "$0")" && pwd)
repo=$(cd -- "$extension_dir/../.." && pwd)
version=$(node -p 'require(process.argv[1]).version' "$extension_dir/package.json")
output="$repo/bin/prettiest-local-$version-darwin-arm64.vsix"
mkdir -p "$repo/bin"
work=$(mktemp -d "$repo/bin/.vscode-stage.XXXXXX")
trap 'rm -rf -- "$work"' EXIT

stage="$work/extension"
mkdir -- "$stage"
cp -- "$extension_dir/"{package.json,package-lock.json,extension.js,lint.js,ssh-mirror.js,schema-cache.js,schema-inventory.js,schema-export.js,schema-retention.js,README.md} "$stage/"
cp -- "$extension_dir/terraform-language-configuration.json" "$stage/"
cp -R -- "$extension_dir/syntaxes" "$stage/"
mkdir -- "$stage/bin"
if [[ $# -eq 0 ]]; then
  python3 "$repo/scripts/package-candidate.py" --guide "$extension_dir/README.md" --output-dir "$work/server"
  artifact="$work/server/prettiest-darwin-arm64"
else
  artifact=$1
fi
(cd -- "$artifact" && shasum -a 256 -c PAYLOAD-SHA256SUMS)
cp -R -- "$artifact/"{LICENSE,licenses} "$stage/"
cp -p -- "$artifact/prettiest" "$stage/bin/prettiest"

cd -- "$stage"
./bin/prettiest lint --help > "$work/lint-help" 2>&1
if ! grep -q -- '-project-root ' "$work/lint-help"; then
  echo "The bundled server must support project-bounded file lint." >&2
  exit 1
fi
./bin/prettiest capabilities --json > server-capabilities.json
node -e '
    const fs = require("node:fs");
    const manifest = require("./package.json");
    const capabilities = require("./server-capabilities.json");
    const ids = capabilities.filter(c => c.lspFormat).map(c => c.language);
    if (ids.includes("terraform")) ids.push("terraform-vars");
    const rangeIds = capabilities.filter(c => c.lspRangeFormat).map(c => c.language);
    if (!ids.length || !capabilities.some(c => c.lintProviders?.length)) throw new Error("The server must support formatting and saved-file lint");
    manifest.prettiestRangeLanguages = rangeIds;
    manifest.activationEvents = ids.map(id => "onLanguage:" + id);
    fs.writeFileSync("package.json", JSON.stringify(manifest, null, 2) + "\n");
  '
rm -f -- server-capabilities.json
npm ci --omit=dev --ignore-scripts --no-audit --no-fund
npx --yes --package @vscode/vsce@3.6.2 vsce package \
  --target darwin-arm64 --allow-missing-repository --out "$stage/prettiest.vsix"
mv -f -- "$stage/prettiest.vsix" "$output"
