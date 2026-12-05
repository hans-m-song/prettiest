# Swift grammar load spike evidence

The control and variants use the pinned GoTreeSitter v0.57.0 module. The
patches are research artifacts and are not applied to the Prettiest checkout.
`measurements.csv` records ten randomized fresh-process samples per case after
one warm-up. `stream-load.patch` is the original measured version used for
`prettiest-stream`. `stream-load-validated.patch` preserves error precedence
and size-limit behavior, and was used for the differential checks. The raw gob
experiment is separate and failed exact recovery parity.

Contents:

- `stream-load.patch`: original streaming patch used in the recorded
  performance measurements.
- `stream-load-validated.patch`: corrected streaming patch used in the
  malformed-input, trailer and full-grammar differential checks.
- `raw-gob-load.patch`: streamed loader plus the uncompressed-gob branch.
- `load_harness.go`: times first and cached calls to `swift.Language()`.
- `measure_batch.py`: parameterized `wait4` measurement driver for macOS.
- `measurements.csv`: samples behind the research note’s medians.
- `binaries.sha256`: hashes and sizes for the measured local executables.
- `loader_validation.go`: standalone differential harness for malformed blobs
  and the complete embedded grammar blob set. The `ignore` build tag keeps it
  out of ordinary package builds.
- `manual-cases.tsv`: exact outputs for the malformed-envelope, trailer,
  corruption and size-limit comparisons.
- `matrix-v0.57.0.tsv`: source blob hashes and re-encoded language hashes for
  all 206 embedded GoTreeSitter grammars.

## Differential validation

The corrected streaming patch preserves the original read-all error order. A
gob decode error is saved while the bounded gzip stream is drained. A gzip
checksum failure or an exceeded decompressed-size limit therefore takes
precedence, as it does in the pinned loader. For a valid gob payload, the
remaining bounded bytes are collected and passed to the existing trailer
decoder after gzip has been fully checked.

The standalone harness compared the baseline and corrected streaming loader
in separate builds. Its 24 cases covered valid legacy data, a valid 32,768-entry
`LargeStateGotos` map with a 293,942-byte encoded trailer, an out-of-range map
entry, missing or malformed trailers, extra trailer bytes, envelope and version
header validation errors, gzip checksum and truncation failures, malformed gob
streams, and exact versus exceeded size limits. The loader restored all 32,768
trailer entries. The output files matched byte-for-byte. The full
`grammar_blobs/*.bin` matrix loaded and re-encoded 206 of 206 blobs with no
errors. Every per-blob source hash, decoded name, encoded length and normalized
re-encoding hash matched. Both matrix output files had SHA-256
`5021b2e7be8b8b56480d5a363917bc7dc64703a3d3d6c7f50d1a9a3712b3947c`.

The larger trailer case crosses the `io.ReadAll` internal buffer size and
checks the loader's actual restored map count. It also exercises the parser's
gob message boundary before trailer decoding.

To repeat the checks, create a baseline modfile and a separate validated
streaming copy from the repository `go.mod` and `go.sum`. The baseline modfile
should replace GoTreeSitter with the pinned v0.57.0 module cache directory.
For the earlier performance reproduction, patch a separate copy with
`stream-load.patch`.

```sh
REPO_DIR="$(pwd)"
SWIFT_LOAD_SCRATCH=/Volumes/Data/tmp/prettiest-swift-load-validation
GOTREESITTER_MODULE=/Volumes/Data/cache/go/pkg/mod/github.com/odvcencio/gotreesitter@v0.57.0
mkdir -p "$SWIFT_LOAD_SCRATCH"

cp go.mod "$SWIFT_LOAD_SCRATCH/base.mod"
cp go.sum "$SWIFT_LOAD_SCRATCH/base.sum"
go mod edit -modfile="$SWIFT_LOAD_SCRATCH/base.mod" \
  -replace="github.com/odvcencio/gotreesitter=$GOTREESITTER_MODULE"

cp -R "$GOTREESITTER_MODULE" "$SWIFT_LOAD_SCRATCH/gotreesitter-stream-validated"
chmod -R u+w "$SWIFT_LOAD_SCRATCH/gotreesitter-stream-validated"
patch -p1 -d "$SWIFT_LOAD_SCRATCH/gotreesitter-stream-validated" \
  -i "$REPO_DIR/docs/research/evidence/2026-11-29-swift-load/stream-load-validated.patch"
cp go.mod "$SWIFT_LOAD_SCRATCH/stream-validated.mod"
cp go.sum "$SWIFT_LOAD_SCRATCH/stream-validated.sum"
go mod edit -modfile="$SWIFT_LOAD_SCRATCH/stream-validated.mod" \
  -replace="github.com/odvcencio/gotreesitter=$SWIFT_LOAD_SCRATCH/gotreesitter-stream-validated"

go build -mod=readonly -modfile="$SWIFT_LOAD_SCRATCH/base.mod" \
  -o "$SWIFT_LOAD_SCRATCH/loader-validation-base" \
  "$REPO_DIR/docs/research/evidence/2026-11-29-swift-load/loader_validation.go"
go build -mod=readonly -modfile="$SWIFT_LOAD_SCRATCH/stream-validated.mod" \
  -o "$SWIFT_LOAD_SCRATCH/loader-validation-stream" \
  "$REPO_DIR/docs/research/evidence/2026-11-29-swift-load/loader_validation.go"

"$SWIFT_LOAD_SCRATCH/loader-validation-base" -mode=cases \
  -swift-blob="$GOTREESITTER_MODULE/grammars/grammar_blobs/swift.bin"
"$SWIFT_LOAD_SCRATCH/loader-validation-stream" -mode=cases \
  -swift-blob="$GOTREESITTER_MODULE/grammars/grammar_blobs/swift.bin"
"$SWIFT_LOAD_SCRATCH/loader-validation-base" -mode=matrix \
  -blob-dir="$GOTREESITTER_MODULE/grammars/grammar_blobs"
"$SWIFT_LOAD_SCRATCH/loader-validation-stream" -mode=matrix \
  -blob-dir="$GOTREESITTER_MODULE/grammars/grammar_blobs"
```

The checks used Go 1.27.1 and did not run the project test suite. They validate
the loader and grammar blobs directly. The corrected patch was later
re-benchmarked in a fresh paired CLI run. Median first-use Swift time changed
from 102.15 ms to 99.99 ms, and peak RSS changed from 117.34 MiB to 93.39 MiB.
The run used nine randomized rounds after one warmup and checked exact CLI
output parity. See [the corrected-patch measurements](../native-tuning-integration/swift-validated.csv).

## Rebuild

Run from the repository root with Go 1.27.1 on macOS ARM64 and a cached
GoTreeSitter v0.57.0 module. These commands create artifacts only in the
scratch directory.

```sh
REPO_DIR="$(pwd)"
SWIFT_LOAD_SCRATCH=/Volumes/Data/tmp/prettiest-swift-load-repro
GOTREESITTER_MODULE=/Volumes/Data/cache/go/pkg/mod/github.com/odvcencio/gotreesitter@v0.57.0
GRAMMAR_TAGS=grammar_subset,grammar_subset_css,grammar_subset_go,grammar_subset_html,grammar_subset_javascript,grammar_subset_swift,grammar_subset_python,grammar_subset_typescript,grammar_subset_yaml

mkdir -p "$SWIFT_LOAD_SCRATCH"
CGO_ENABLED=0 go build -mod=readonly -trimpath -buildvcs=false -tags="$GRAMMAR_TAGS" -o "$SWIFT_LOAD_SCRATCH/prettiest-gzip" ./cmd/prettiest

cp -R "$GOTREESITTER_MODULE" "$SWIFT_LOAD_SCRATCH/gotreesitter-stream"
chmod -R u+w "$SWIFT_LOAD_SCRATCH/gotreesitter-stream"
patch -p1 -d "$SWIFT_LOAD_SCRATCH/gotreesitter-stream" -i "$REPO_DIR/docs/research/evidence/2026-11-29-swift-load/stream-load.patch"
cp go.mod "$SWIFT_LOAD_SCRATCH/stream.mod"
cp go.sum "$SWIFT_LOAD_SCRATCH/stream.sum"
go mod edit -modfile="$SWIFT_LOAD_SCRATCH/stream.mod" -replace="github.com/odvcencio/gotreesitter=$SWIFT_LOAD_SCRATCH/gotreesitter-stream"
CGO_ENABLED=0 go build -mod=readonly -trimpath -buildvcs=false -modfile="$SWIFT_LOAD_SCRATCH/stream.mod" -tags="$GRAMMAR_TAGS" -o "$SWIFT_LOAD_SCRATCH/prettiest-stream" ./cmd/prettiest

cp -R "$GOTREESITTER_MODULE" "$SWIFT_LOAD_SCRATCH/gotreesitter-raw"
chmod -R u+w "$SWIFT_LOAD_SCRATCH/gotreesitter-raw"
patch -p1 -d "$SWIFT_LOAD_SCRATCH/gotreesitter-raw" -i "$REPO_DIR/docs/research/evidence/2026-11-29-swift-load/raw-gob-load.patch"
gzip -cd "$GOTREESITTER_MODULE/grammars/grammar_blobs/swift.bin" > "$SWIFT_LOAD_SCRATCH/gotreesitter-raw/grammars/grammar_blobs/swift.bin"
cp go.mod "$SWIFT_LOAD_SCRATCH/raw.mod"
cp go.sum "$SWIFT_LOAD_SCRATCH/raw.sum"
go mod edit -modfile="$SWIFT_LOAD_SCRATCH/raw.mod" -replace="github.com/odvcencio/gotreesitter=$SWIFT_LOAD_SCRATCH/gotreesitter-raw"
CGO_ENABLED=0 go build -mod=readonly -trimpath -buildvcs=false -modfile="$SWIFT_LOAD_SCRATCH/raw.mod" -tags="$GRAMMAR_TAGS" -o "$SWIFT_LOAD_SCRATCH/prettiest-rawgob" ./cmd/prettiest

CGO_ENABLED=0 go build -mod=readonly -trimpath -buildvcs=false -tags=grammar_subset,grammar_subset_swift -o "$SWIFT_LOAD_SCRATCH/load-gzip" "$REPO_DIR/docs/research/evidence/2026-11-29-swift-load/load_harness.go"
CGO_ENABLED=0 go build -mod=readonly -trimpath -buildvcs=false -modfile="$SWIFT_LOAD_SCRATCH/stream.mod" -tags=grammar_subset,grammar_subset_swift -o "$SWIFT_LOAD_SCRATCH/load-stream" "$REPO_DIR/docs/research/evidence/2026-11-29-swift-load/load_harness.go"
CGO_ENABLED=0 go build -mod=readonly -trimpath -buildvcs=false -modfile="$SWIFT_LOAD_SCRATCH/raw.mod" -tags=grammar_subset,grammar_subset_swift -o "$SWIFT_LOAD_SCRATCH/load-rawgob" "$REPO_DIR/docs/research/evidence/2026-11-29-swift-load/load_harness.go"
```

Then run the persisted driver:

```sh
python3 "$REPO_DIR/docs/research/evidence/2026-11-29-swift-load/measure_batch.py" \
  --baseline "$SWIFT_LOAD_SCRATCH/prettiest-gzip" \
  --stream "$SWIFT_LOAD_SCRATCH/prettiest-stream" \
  --raw-gob "$SWIFT_LOAD_SCRATCH/prettiest-rawgob" \
  --load-baseline "$SWIFT_LOAD_SCRATCH/load-gzip" \
  --load-stream "$SWIFT_LOAD_SCRATCH/load-stream" \
  --load-raw-gob "$SWIFT_LOAD_SCRATCH/load-rawgob" \
  --swift-corpus "$GOTREESITTER_MODULE/grammars/testdata/swift_corpus/swift-algorithms_Chunked.swift" \
  --output "$SWIFT_LOAD_SCRATCH/reproduced.csv"
```

The measurement driver uses `fork`/`exec` and `wait4`, and converts macOS
`ru_maxrss` bytes to MiB. It waits before reading child stdout; the fixtures
measured here emitted at most 27.8 KB, and none of the recorded runs blocked.
Wall time includes launch and output collection; CPU is child user plus system
time. Use concurrent stdout draining if adapting it to larger outputs. The CSV
in this folder is the original recorded run; reruns will vary with host load
and filesystem cache state.
