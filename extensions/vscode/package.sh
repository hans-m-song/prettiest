#!/usr/bin/env bash
set -euo pipefail

# GoReleaser invokes post-build hooks for each CLI target.
target=darwin-arm64
if [[ ${1:-} == --goreleaser ]]; then
  case "${2:-}/${3:-}" in
    darwin/arm64) target=darwin-arm64 ;;
    linux/arm64) target=linux-arm64 ;;
    linux/amd64) target=linux-x64 ;;
    *) echo "Unsupported VSIX target: ${2:-}/${3:-}" >&2; exit 1 ;;
  esac
fi

extension_dir=$(cd -- "$(dirname -- "$0")" && pwd)
repo=$(cd -- "$extension_dir/../.." && pwd)
version=$(node -p 'require(process.argv[1]).version' "$extension_dir/package.json")
output="$repo/bin/prettiest-local-$version-$target.vsix"
mkdir -p "$repo/bin"
work=$(mktemp -d "$repo/bin/.vscode-stage.XXXXXX")
trap 'rm -rf -- "$work"' EXIT

stage="$work/extension"
mkdir -- "$stage"
cp -- "$extension_dir/"{package.json,package-lock.json,extension.js,lint.js,ssh-mirror.js,schema-cache.js,schema-inventory.js,schema-export.js,schema-retention.js,README.md} "$stage/"
cp -- "$extension_dir/terraform-language-configuration.json" "$stage/"
cp -R -- "$extension_dir/syntaxes" "$stage/"
mkdir -- "$stage/bin"
probe="$stage/bin/prettiest"
if [[ ${1:-} == --goreleaser ]]; then
  target_binary=$4
  cp -p -- "$target_binary" "$stage/bin/prettiest"
  cp -- "$repo/LICENSE" "$stage/"
  # Include the same third-party notices as the CLI release archive.
  mkdir -p "$stage/licenses"
  (cd "$repo" && find third_party -type f \( -name '*LICENSE*' -o -name NOTICE -o -name NOTICES.md -o -name PATENTS \) -print0 |
    tar -cf - --null -T -) | tar -xf - -C "$stage/licenses"
  # Probe the same source and grammar selection on the build host. The
  # target executable above is copied byte-for-byte and never executed here.
  tags=$(go version -m "$target_binary" | sed -n 's/^[[:space:]]*build[[:space:]]*-tags=//p')
  [[ -n "$tags" ]]
  probe="$work/host-prettiest"
  (cd "$repo" && GOOS=$(go env GOHOSTOS) GOARCH=$(go env GOHOSTARCH) CGO_ENABLED=0 \
    go build -mod=readonly -tags "$tags" -o "$probe" ./cmd/prettiest)
  mkdir -p "$repo/dist/vscode"
  output="$repo/dist/vscode/${output##*/}"
else
  if [[ $# -eq 0 ]]; then
    python3 "$repo/scripts/package-candidate.py" --guide "$extension_dir/README.md" --output-dir "$work/server"
    artifact="$work/server/prettiest-darwin-arm64"
  else
    artifact=$1
  fi
  (cd -- "$artifact" && shasum -a 256 -c PAYLOAD-SHA256SUMS)
  cp -R -- "$artifact/"{LICENSE,licenses} "$stage/"
  cp -p -- "$artifact/prettiest" "$stage/bin/prettiest"
fi

cd -- "$stage"
"$probe" lint --help > "$work/lint-help" 2>&1
if ! grep -q -- '-project-root ' "$work/lint-help"; then
  echo "The bundled server must support project-bounded file lint." >&2
  exit 1
fi
"$probe" capabilities --json > server-capabilities.json
node -e '
    const fs = require("node:fs");
    const manifest = require("./package.json");
    const capabilities = require("./server-capabilities.json");
    const ids = capabilities.filter(c => c.lspFormat).map(c => c.language);
    if (ids.includes("terraform")) ids.push("terraform-vars");
    const rangeIds = capabilities.filter(c => c.lspRangeFormat).map(c => c.language);
    if (!ids.length || !capabilities.some(c => c.lintProviders?.length)) throw new Error("The server must support formatting and saved-file lint");
    const buffers = capabilities.filter(c => c.language !== "terraform" && c.language !== "terraform-vars");
    manifest.prettiestBufferLanguages = Object.fromEntries(["lspCompletion", "lspHover", "lspDefinition", "lspSemanticTokens"].map(op =>
      [op, buffers.filter(c => c[op]).map(c => c.language)]));
    manifest.prettiestRangeLanguages = rangeIds;
    manifest.prettiestFormattingLanguages = ids;
    manifest.prettiestOutlineLanguages = capabilities.filter(c => c.lspDocumentSymbols).map(c => c.language);
    manifest.activationEvents = [...new Set([...ids,...manifest.prettiestOutlineLanguages])].map(id => "onLanguage:" + id);
    fs.writeFileSync("package.json", JSON.stringify(manifest, null, 2) + "\n");
  '
rm -f -- server-capabilities.json
npm ci --omit=dev --ignore-scripts --no-audit --no-fund
npx --yes --package @vscode/vsce@3.6.2 vsce package \
  --target "$target" --allow-missing-repository --out "$stage/prettiest.vsix"
mv -f -- "$stage/prettiest.vsix" "$output"
