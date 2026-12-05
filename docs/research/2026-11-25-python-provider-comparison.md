# Python provider comparison: Ruff + ty vs Ruff + Pyrefly

Research snapshot: 25 November 2026. This is an independent research spike only. It does not approve a Python milestone, change the formatter or parser plan, or establish user acceptance. Prettiest still defers Python language intelligence and linting; see [roadmap](../roadmap.md#deferred-candidates), [canonical decisions](../decisions.md), and the [24 November provider survey](2026-11-24-python-language-intelligence.md).

## Behavioral reference for native Go

Use Ruff, ty, Pyrefly and Pyright as external research references. The product implementation may import existing native Go libraries under the [native Go requirement](../decisions.md#native-go-requirement-25-november-2026). In this bounded LSP run, ty and Pyright both refreshed a consumer’s inferred type after an unsaved change to its imported provider. Pyrefly refreshed hover on the changed provider itself, but kept the consumer’s old imported type and diagnostic. This is a material correctness difference for editor work; the exact cause and generality remain unknown.

The local timing observations also favor ty for process initialization in this one run. They are one sample per provider on one machine, and do not establish a general performance win. Keep the recommendation provisional: ty is still pre-1.0, Pyright’s first LSP diagnostic event was empty even though its CLI reported the expected type error, and RSS could not be measured in the sandbox.

## Compared tools and interface

| Candidate | Role in pair | Runtime and interface used | License and embedding notes |
| --- | --- | --- | --- |
| Ruff 0.17.4 | Lint diagnostics alongside every type server | Native executable; LSP launched as ruff server | MIT. Ruff publishes Rust crates, but explicitly says their interfaces do not follow semantic versioning and are not stable. Use its CLI/LSP process boundary for this comparison. |
| ty 0.0.107 | Type analysis with Ruff | Native executable; LSP launched as ty server | MIT. This is a pre-1.0 Beta release. The reviewed docs expose CLI/LSP operation; no supported Go embedding API was identified. |
| Pyrefly 1.5.0 | Alternative type analysis with Ruff | Native executable; LSP launched as pyrefly lsp | MIT. Project documentation describes it as stable. The reviewed entry points are CLI and LSP; no supported Go embedding API was identified. |
| Pyright 1.1.414 | Type-checking and LSP reference | npm package, launched as pyright-langserver --stdio under Node 24.19.0 | MIT. The package declares Node.js >=14. It is a useful reference but adds a Node runtime or bundled Node helper to a standalone Go distribution. |

The version numbers above are the actual local binaries/packages used, not current “latest” claims. Ruff’s LSP is useful for lint diagnostics, code actions, and fixes; its formatter is a separate style implementation and is not proposed as a replacement for Prettier’s Python printer. The provider process boundary used here is the documented LSP path. The Go project would still need to decide helper discovery, packaging, lifecycle, cancellation, and version updates. A full native-library embedding or binary redistribution audit was not part of this spike.

## Workspace and interpreter

The workspace was a codeload archive of [encode/httpx tag 0.28.1](https://github.com/encode/httpx/tree/0.28.1). The downloaded archive SHA-256 was 61fe412dd34b6d95197feb9dbfb6a6e2c749197b67287b2f75925ec257bb41ae. Its package declares Python >=3.8. The scratch virtual environment used CPython 3.14.8 on macOS 27.2.1 arm64 and installed httpx editable with its runtime dependencies: anyio 4.16.0, certifi 2026.11.20, h11 0.16.0, httpcore 1.0.9, idna 3.20, and typing-extensions 4.16.0.

All three type servers were pointed at that same venv and configured for Python 3.14. ty used the .venv environment, Pyrefly used .venv/bin/python, and Pyright used the project venv path and interpreter setting. Ruff used httpx’s project configuration and requires-python metadata; its target-version behavior was not overridden. The source supports 3.8, but this probe did not test a 3.8 target or version-boundary syntax.

The open fixture consisted of a small provider module importing httpx.Client and a consumer module assigning the provider’s result to int. Both files were placed in the downloaded workspace and opened in the LSP session. The provider was changed only in the LSP buffer from returning Client to returning int; the unchanged consumer stayed open. The focused Pyrefly follow-up used an incremental LSP range edit at the provider annotation and confirmed that the open provider’s hover changed to int. The on-disk provider stayed unchanged.

The checkers share the installed project environment, not their bundled standard-library stubs or analysis defaults. ty, Pyrefly, and Pyright can use the selected interpreter/environment to locate package paths; each brings its own type information. Third-party typing quality therefore depends on package inline annotations, .pyi files, and PEP 561 stub distributions. Exact bundled stubs and transitive notices still need a release-specific audit.

## Observed LSP behavior

| Observation | Ruff + ty | Ruff + Pyrefly | Ruff + Pyright |
| --- | --- | --- | --- |
| Initial hover at the consumer call | Resolved build_value() -> Client | Resolved build_value() -> Client | Resolved build_value() -> Client |
| Definition from consumer | Resolved to the provider module | Resolved to the provider module | Resolved to the provider module |
| Consumer after unsaved provider edit | Hover changed to int; no post-edit consumer diagnostic arrived in the captured interval, so clearing was not directly observed | Consumer hover and assignment diagnostic remained Client-based. A correct incremental follow-up confirmed the provider buffer itself changed to int, while the consumer stayed stale. | Hover changed to int. |
| Initial type diagnostic | invalid-assignment for Client assigned to int | bad-assignment for Client assigned to int | First LSP publish for consumer was empty; separate Pyright CLI output reported reportAssignmentType for the same mismatch. The LSP diagnostic timing/configuration is unresolved. |
| Ruff diagnostics captured on the open consumer | None observed; provider URI not separately captured | None observed; provider URI not separately captured | None observed; provider URI not separately captured |

For the corrected Pyrefly follow-up, the changed provider hover showed an int return type and the provider reported a bad-return diagnostic because the focused edit changed the annotation but intentionally left the old Client-returning body. The consumer still reported that Client was not assignable to int. This corroborates that the provider buffer changed while the dependent view did not. The first full-document edit also failed to refresh the consumer within eight seconds.

This is a single small import graph inside a real package workspace, not a broad Pyrefly defect claim. The follow-up did not isolate whether the stale import comes from dependency invalidation, project configuration, or another LSP behavior. Preserve it as a reproducible question for any next spike.

Ruff returned no diagnostics for these minimal files. That does not establish type checking: the expected type mismatch came from ty, Pyrefly, or Pyright. Diagnostic codes and wording differ between type servers, so a Prettiest contract must normalize or preserve provider-specific details deliberately.

## Relative timings and resource limits

Each candidate ran with the same Ruff server and one type server concurrently. There was one fresh process pair per candidate. Measurements are request/response times from the Python LSP client on the local host, not editor paint latency.

| Pair | Type server spawn to initialize | First consumer hover | Median of 8 warm hovers | Provider edit to updated consumer hover |
| --- | ---: | ---: | ---: | ---: |
| Ruff + ty | 6.9 ms | 0.2 ms | 0.07 ms | 0.3 ms |
| Ruff + Pyrefly | 25.5 ms | 36.8 ms | 0.04 ms | No update observed within 8 s in the full-text probe; the corrected range follow-up still showed stale consumer hover after 0.5 s. |
| Ruff + Pyright | 86.9 ms | 1.5 ms | 0.11 ms | 2.5 ms |

Ruff initialization was 3.2–4.2 ms across these runs. Pyrefly used lazy-blocking workspace indexing and build-system-blocking flags for the probe, so its first-hover time includes its initial indexing path. These timings are single-run observations with no warm/cold repetitions, no confidence interval, and no large-file throughput or edit-latency distribution. Do not treat sub-millisecond medians as end-user performance guarantees.

The macOS sandbox denied process inspection: invoking ps returned Operation not permitted. RSS is therefore unmeasured. No concurrent process-tree peak, binary bundle size, disk footprint, or CPU profile is claimed.

For external context, Microsoft’s [python-lsp-compare snapshot generated 22 November 2026](https://github.com/microsoft/python-lsp-compare/blob/main/latest-results.md) reports six suites with 150 common measured requests each for ty 0.0.107 and Pyright 1.1.414: mean measured request time was 4.15 ms for ty and 89.28 ms for Pyright. The same report lists Pyrefly 1.5.0 across eight suites, but marks that aggregate unsuccessful with two failed points; it is not a clean three-way semantic comparison. The harness excludes environment setup and validates non-empty responses, not exact semantic equivalence. This is upstream evidence, not a reproduction of its workloads or a Prettiest speed claim.

## Interpreter, stubs, licenses, and distribution

The selected interpreter is analysis context: it supplies environment paths and interpreter version/platform information; it is not evidence that any provider executes the project. Ruff’s primary job is linting and it does not supply type-aware navigation. The separate type servers combine their own bundled standard-library type data with installed project packages and stubs. PEP 561 specifies how typed packages and stub-only distributions advertise typing support.

Upstream licenses for these projects are MIT. That is not a complete redistribution audit: standard-library stubs, transitive dependencies, notices, and release-specific binary contents must be checked at the exact pinned versions. Ruff explicitly documents unstable Rust crate APIs. No maintained Go binding or stable library integration path was found for ty or Pyrefly in the reviewed documentation. The low-coupling route remains launching the documented server process. Pyright uses Node; the two Rust-native candidate pairs avoid adding Node, but still require native helper distribution and interpreter/environment discovery.

## Remaining unknowns

- Whether Pyrefly 1.5.0’s stale consumer result reproduces on a second project or with an alternate documented LSP configuration.
- Whether Pyright’s empty initial LSP diagnostic was a startup race, server setting, or a normal diagnostic-mode choice. Its CLI did report the mismatch.
- Completion, references, rename, code actions, fixes, cancellation, malformed files, and large-project indexing were not compared.
- No Python 3.8 target, missing-stub case, namespace package, or distribution-platform matrix was covered.
- RSS, CPU, total process-tree memory, startup-to-first-correct-diagnostic distribution, and edit latency under representative edits remain unmeasured.
- The exact embedded-stub notices, dependencies, update policy, and helper packaging model require a pinned release audit.

## Sources

- [Ruff editor integration](https://docs.astral.sh/ruff/editors/), [Ruff versioning and crate API stability](https://docs.astral.sh/ruff/versioning/), and [Ruff project license](https://github.com/astral-sh/ruff/blob/main/LICENSE).
- [ty language-server features](https://docs.astral.sh/ty/features/language-server/), [ty interpreter and environment configuration](https://docs.astral.sh/ty/reference/configuration/), [ty license](https://github.com/astral-sh/ty/blob/main/LICENSE), and [ty release metadata](https://github.com/astral-sh/ty/blob/main/pyproject.toml).
- [Pyrefly IDE/LSP support](https://pyrefly.org/en/docs/IDE/), [Pyrefly interpreter configuration](https://pyrefly.org/en/docs/configuration/), [Pyrefly project](https://github.com/pyrefly-org/pyrefly), and [Pyrefly license](https://github.com/pyrefly-org/pyrefly/blob/main/LICENSE).
- [Pyright import resolution](https://github.com/microsoft/pyright/blob/main/docs/import-resolution.md), [Pyright settings](https://github.com/microsoft/pyright/blob/main/docs/settings.md), and [npm package runtime/license metadata](https://github.com/microsoft/pyright/blob/1.1.414/packages/pyright/package.json).
- [Python typing package specification, PEP 561](https://peps.python.org/pep-0561/) and [typeshed README/license](https://github.com/python/typeshed/blob/main/README.md).
- [Language Server Protocol textDocument/didChange](https://microsoft.github.io/language-server-protocol/specifications/lsp/3.17/specification/#textDocument_didChange).
- [httpx 0.28.1 source tag](https://github.com/encode/httpx/tree/0.28.1).
- [python-lsp-compare harness](https://github.com/microsoft/python-lsp-compare/blob/main/README.md) and [22 November 2026 results](https://github.com/microsoft/python-lsp-compare/blob/main/latest-results.md).

## Evidence

Raw results, follow-up observation, pinned fixture, and the LSP client are stored in [the evidence artifact](evidence/2026-11-25-python-provider-comparison.tar.gz) and [machine-readable JSON](evidence/2026-11-25-python-provider-comparison.json). The archive README records exact local setup paths and commands. No editor installation, project source, or product test suite was changed.
