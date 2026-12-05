# REA binary inventory and profiler evidence

Collected 29 November 2026 on macOS ARM64. This folder records shipped-artifact
identity and bounded profiler evidence for the binary performance note. Static
inspection, source provenance and runtime measurements are separate evidence.

## REA route and evidence IDs

REA MCP tools were absent in the active session, so the pinned REA CLI fallback
was used to perform the actual inspections. The initial Ruff and swift-format
Mach-O attempts hit sandbox process/cache permission errors; their error JSON is
retained. The bounded read-only retries completed with escalation. No Ghidra
provider was configured, and no provider was installed.

```sh
npx -y rea-agents@6.7.0 inspect-go-binary bin/resource-spikes/prettiest --format json --full-output
npx -y rea-agents@6.7.0 inspect-macho /Volumes/Data/cache/prettiest-uv/archive-v0/mBeRR_PBhKD4BPRo/bin/ruff --format json --full-output
npx -y rea-agents@6.7.0 inspect-macho /Volumes/Data/Applications/Xcode.app/Contents/Developer/Toolchains/XcodeDefault.xctoolchain/usr/bin/swift-format --format json --full-output
```

Version and platform checks were run directly against the selected upstream
tools:

```sh
/Volumes/Data/cache/prettiest-uv/archive-v0/mBeRR_PBhKD4BPRo/bin/ruff --version
file /Volumes/Data/cache/prettiest-uv/archive-v0/mBeRR_PBhKD4BPRo/bin/ruff
/Volumes/Data/Applications/Xcode.app/Contents/Developer/Toolchains/XcodeDefault.xctoolchain/usr/bin/swift-format --version
xcodebuild -version
file /Volumes/Data/Applications/Xcode.app/Contents/Developer/Toolchains/XcodeDefault.xctoolchain/usr/bin/swift-format
shasum -a 256 bin/resource-spikes/prettiest /Volumes/Data/cache/prettiest-uv/archive-v0/mBeRR_PBhKD4BPRo/bin/ruff /Volumes/Data/Applications/Xcode.app/Contents/Developer/Toolchains/XcodeDefault.xctoolchain/usr/bin/swift-format
```

| Artifact | Local version / source identity | SHA-256 | REA Evidence ID | Retained result |
| --- | --- | --- | --- | --- |
| `bin/resource-spikes/prettiest` | Go 1.27.1; source revision `3caf336daeb2ececf23a31162eb9a7211ae4301a` (`vcs.modified=true`); GoTreeSitter v0.57.0 | `e8cdcbf5797620517f9e7376b44f1f93b3ef272d0e0a4a24feaa4bba8a119886` | `ev_1bad33a12bf955d5c07e462928c0edf8cae461112b3168fd59783e4f0605cfbe` | [prettiest-go.json](prettiest-go.json) |
| `ruff` in the local uv archive | Ruff 0.17.5; commit `c91de8a012cb87efe279b762020a0d28dd75ddb5` | `1af9b4c19c81c8cc3ead3b71ad1d38f89a18d0e5ed8e39f7611a07977b23ea01` | `ev_7a197659f0cdbedfc8af82f2f5a96e614902f0b99a97dc9d8d6ad38dddfd27d7` | [ruff-macho.json](ruff-macho.json) |
| Xcode toolchain `swift-format` | `--version` reports 6.4.4; Xcode 27.2 build 27B52 | `84e1f9e87a0f893eb23d70a25cf5bc065e11f3bbc80dde8e782cf4dd2b444783` | `ev_343680a3a1e1222ba3f3fca6abebb4801b567ccfd13fceca9cc5df7decbabd57` | [swift-format-macho.json](swift-format-macho.json) |

REA identifies Prettiest as arm64 Mach-O and reports embedded build metadata,
not function code or runtime behavior. Its metadata lists the pinned
GoTreeSitter dependency and source commit, but the dirty flag means that commit
does not identify every compiled source byte.

The Ruff Mach-O inventory records arm64, macOS minimum 11.0, SDK 11.0, LLD
23.1.1, a 21,397,504-byte `__TEXT` segment and 194 symbol-table entries. The
installed `ruff --version` agrees with upstream release 0.17.5. The official
[release page](https://github.com/astral-sh/ruff/releases/tag/0.17.5) identifies
commit `c91de8a`; the corresponding [full commit](https://github.com/astral-sh/ruff/commit/c91de8a012cb87efe279b762020a0d28dd75ddb5)
provides the pinned source. Mach-O structure does not identify hot functions.

The swift-format inventory records arm64, macOS minimum 14.0, SDK 27.2,
linker 27106.1, and an empty exports trie. REA's linked-tool metadata shows no
dynamic exports; its static inventory cannot attribute runtime cost. The local
version string `6.4.4` identifies the installed toolchain binary, not a source
commit. Upstream's [604.0.0 release](https://github.com/swiftlang/swift-format/releases/tag/604.0.0)
is a relevant Swift 6.4 source-family reference: its
[Package.swift](https://github.com/swiftlang/swift-format/blob/604.0.0/Package.swift)
pins SwiftSyntax 604.0.0. The project's [version guidance](https://github.com/swiftlang/swift-format/blob/main/README.md#matching-swift-format-to-your-swift-version)
documents its SwiftSyntax-aligned numbering and compatibility limits. This
supports the source-family comparison, but does not prove Xcode bundled that
exact tag or source commit; the binary's packaging/cherry-pick set remains
unknown.

## Bounded Prettiest profile

One 2-second-limited Time Profiler recording was captured against the exact
Prettiest binary on the 17-byte Swift fixture. The command ran from the
repository root:

```sh
xcrun xctrace record --template 'Time Profiler' --time-limit 2s \
  --output /Volumes/Data/tmp/prettiest-rea-profile/prettiest-swift-small-2s.trace \
  --launch -- bin/resource-spikes/prettiest format --language swift \
  internal/format/testdata/upstream/swift.input
```

The formatter returned 1 because this input changes; its 20-byte output SHA-256
matches the expected fixture. xctrace saved the recording but returned status 54.
The compact, host-sanitized extraction is
[prettiest-swift-small-profile.json](prettiest-swift-small-profile.json). It
contains 150 sample rows (111 with nonempty stacks); 89 top frames resolve to
Prettiest. Repeated stack names include gob decoding, gzip decoding and
GoTreeSitter grammar table construction. The sample window is about 185 ms and
startup-focused. Counts are sample/stack occurrences, not time percentages or
a stable ranking.

Raw xctrace bundles and XML exports stay under
`/Volumes/Data/tmp/prettiest-rea-profile/`. The bundle tree digest and the
compact export digest are retained in the JSON. An earlier large-fixture
recording had no time limit, ran 85.443 seconds before it was stopped, and
captured only eight startup/scheduler samples before the child was killed. It is
discarded for attribution; its host-identifying TOC was removed from this
repository. The scratch copy remains outside the checkout.

The unprofiled bounded runner
[`run-bounded.py`](run-bounded.py) records one-shot CLI output, status, elapsed
time and hashes for both 17-byte and 27,814-byte Swift fixtures in
[`prettiest-direct.json`](prettiest-direct.json). These two launches are
smoke-duration observations, not benchmark samples.

## Attribution sources and limits

The cross-tool and multi-run results are in
[`../tuning-stages/README.md`](../tuning-stages/README.md),
[`../tuning-stages/stages.csv`](../tuning-stages/stages.csv),
[`../tuning-stages/python-cpu.txt`](../tuning-stages/python-cpu.txt),
[`../tuning-stages/python-cumulative.txt`](../tuning-stages/python-cumulative.txt),
[`../tuning-stages/python-alloc.txt`](../tuning-stages/python-alloc.txt),
and [`../tuning-stages/swift-cli.json`](../tuning-stages/swift-cli.json).
`linked-calls.txt` records disassembly at the parser and loader API boundaries;
the source references are pinned by the existing Go module and the
[GoTreeSitter v0.57.0 Swift loader](https://github.com/odvcencio/gotreesitter/blob/v0.57.0/grammars/swift/swift.go#L13-L22).

Ruff's original one-file CLI trace is
[`ruff-trace.txt`](../tuning-stages/ruff-trace.txt). It records `format_path`,
`Printer::print`, and 12.16 ms for that checked fixture. Ruff's formatter and
Rayon file traversal sources are linked in the main research report. This
high-level trace does not divide its time among parsing, layout and printing.

REA's built-in Go inspection gives build/module provenance only. Its Mach-O
inspection gives load commands, symbols/imports and layout, not a profile or
decompilation. The exact time attribution therefore comes from the separate
multi-run stage clocks and Go CPU profile; those source-instrumented runs are
not the exact shipped executable. Keep those distinctions when reusing these
records.
