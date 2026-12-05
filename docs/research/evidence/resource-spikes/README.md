# Reproduce the resource experiments

Run from the repository root on Darwin ARM64 using Go 1.27.1 and Python 3.11 or newer. The runner records peak RSS, user plus system CPU time and wall time per fresh process. It retains one warmup per variant outside the recorded seven samples and rotates the starting variant each round. It verifies the output SHA-256 and exit code on every launch. RSS units include resident code and data. Go allocation profiles measure cumulative allocation and answer a different question.

Build three executables in a scratch directory. `compact` is the published-tree memory improvement in this batch. `base` is the previous working copy. To reproduce that baseline without reverting the working checkout, reverse the recorded patch on a scratch copy of the source and supply a Go build overlay. The sample commands use a shell variable named `build`.

```sh
build=$(mktemp -d)
evidence=docs/research/evidence/resource-spikes
tags=$(sed -n 's/^      GRAMMAR_TAGS: //p' .github/workflows/golangci-lint.yml)
CGO_ENABLED=0 go build -trimpath -pgo=off -tags="$tags" -o "$build/compact" ./cmd/prettiest
cp internal/parse/recovery.go "$build/recovery.go"
patch -R "$build/recovery.go" < "$evidence/compact.patch"
python3 -c 'import json,sys,pathlib; p=pathlib.Path; print(json.dumps({"Replace":{str(p("internal/parse/recovery.go").resolve()):str(p(sys.argv[1]).resolve())}}))' "$build/recovery.go" > "$build/old.json"
CGO_ENABLED=0 go build -overlay="$build/old.json" -trimpath -pgo=off -tags="$tags" -o "$build/base" ./cmd/prettiest
CGO_ENABLED=0 go test -overlay="$build/old.json" -pgo=off -tags="$tags" -run '^$' \
  -bench 'Benchmark(FormatAgainstUpstreamCases|JSONTextFixtures|PythonStages)$' -benchtime=150ms \
  -cpuprofile="$build/training.pprof" -o "$build/format.test" ./internal/format
CGO_ENABLED=0 go build -overlay="$build/old.json" -trimpath -tags="$tags" \
  -pgo="$build/training.pprof" -o "$build/pgo" ./cmd/prettiest
```

The npm CLI lockfile and both small inputs are already in the repository. Supply absolute paths for the HTTPX 0.28.1 client file, original Ruff 0.17.5, Prettier 3.10.1 CLI and swift-format 6.4.4. The second real lockfile comes from [VS Code 1.100.0](https://raw.githubusercontent.com/microsoft/vscode/1.100.0/package-lock.json). Download it to `$build/vscode-lock.json`. Its SHA-256 is `a1bc78b03512dd20b80e4a2ebb66f3713c5c939112c35307fd03d038ff233cd9`. To reproduce the deliberately scaled fixture, use the unchanged input bytes:

```sh
python3 -c 'from pathlib import Path as P; import sys; d=P(sys.argv[1]); (d/"combined.json").write_bytes(b"{\n\"npm\":"+P("internal/format/testdata/json-fixtures/npm-cli-lock/input.json.txt").read_bytes()+b",\n\"vscode\":"+(d/"vscode-lock.json").read_bytes()+b"}\n")' "$build"
node "$prettier" --no-config --no-editorconfig --parser json < "$build/vscode-lock.json" > "$build/vscode.expected"
node "$prettier" --no-config --no-editorconfig --parser json < "$build/combined.json" > "$build/combined.expected"
```

In copies of the two `.json.in` manifests replace `@ROOT@`, `@BUILD@`, `@CLIENT@`, `@RUFF@`, `@PRETTIER@`, and `@SWIFT@` with their absolute paths. Run `python3 "$evidence/measure.py" matrix.json runtime-results.json` and repeat with `scale.json`. The original samples are in [measurements.csv](measurements.csv). Fresh processes ran with a warm filesystem cache on a shared machine. Seven samples establish local medians, with limited resolution for small differences. Timing includes the stdout file write. The stream formatter also stages input and output in scratch files, so its lower process RSS comes with additional storage I/O. On macOS, file-cache memory is outside the child's RSS accounting.

### Go project workers

Use the installed Go 1.27.1 distribution. The driver checks formatted bytes for every file and validates reported changes on every timed launch.

```sh
cp cmd/prettiest/format.go "$build/worker-format.go"
patch "$build/worker-format.go" < "$evidence/go-project-workers.patch"
python3 -c 'import json,sys,pathlib; p=pathlib.Path; print(json.dumps({"Replace":{str(p("cmd/prettiest/format.go").resolve()):str(p(sys.argv[1]).resolve())}}))' "$build/worker-format.go" > "$build/workers.json"
CGO_ENABLED=0 go build -overlay="$build/workers.json" -trimpath -pgo=off -tags="$tags" -o "$build/workers" ./cmd/prettiest
python3 "$evidence/go_project.py" "$(go env GOROOT)/src" "$build/compact" "$build/workers" "$(go env GOROOT)/bin/gofmt" "$build/go-scale.csv"
```

### Python confirmation

Use the 54 relative paths in `exact_output_match_files` in [the HTTPX manifest](../project-workers/httpx-workspace-results.json). Join each to the HTTPX 0.28.1 source root in manifest order. For each path, compare the original bytes with both `prettiest format FILE` and `ruff format --isolated --no-cache --stdin-filename FILE - < FILE`. For timing, give all 54 paths to `prettiest format` and to `env RAYON_NUM_THREADS=1 ruff format --isolated --no-cache --check --silent`. The existing measurement driver expects exit zero and empty stdout for both report commands. Use empty files for the source and expected-output fields. [Final seven-round measurements](python54-final.json)
