# M07-T14: Python CLI lint and formatting

The 25 November 2026 batch adds an in-process Python lint and formatting slice. It uses the Python grammar in the existing native Go GoTreeSitter dependency. Saved .py and .pyi files share the same parser. Go build and release packages include the Python grammar alongside TypeScript and YAML. The earlier [Python provider comparison](../../research/2026-11-25-python-provider-comparison.md) remains a reference for future editor or type-aware work.

## Try the CLI

```sh
prettiest capabilities --language python
prettiest format path/to/file.py
prettiest format --write path/to/file.py
prettiest lint --provider python-native --json path/to/file.py
prettiest lint --language python --workspace path/to/project
```

Workspace discovery recognizes a top-level pyproject.toml or Python source file. Explicit language selection also works with a src-only workspace. Python directory discovery skips virtual environments and bytecode caches. Formatting accepts stdin with --language python or --stdin-filepath name.py. The existing CLI exit contract applies.

## Coverage

Lint reports grammar diagnostics and E722 for a bare except. Explicitly typed handlers and handlers containing a direct bare re-raise are exempt. Inline comment directives on the handler line can suppress the rule with a blanket noqa or an explicit E722 code. Standalone file-wide ruff and flake8 noqa comments are recognized, including explicit E722 lists. Range-wide suppressions, project configuration and additional Ruff rules remain open. The syntax checks cover parser recovery and empty required suites and selected invalid exception handlers; Python compilation, import resolution and type checking are separate capabilities.

Formatting adjusts horizontal whitespace around assignments and supported operators, after commas in supported containers, around dictionary and type-annotation colons, around return-type arrows and around defaults of typed parameters. It preserves indentation, line endings, comments, string contents and line breaks. A physical line marked `# fmt: skip` is protected, as are regions delimited by `# fmt: off` and `# fmt: on`. Files with reported syntax diagnostics retain their original bytes.

## Candidate verification

On macOS ARM64 the candidate matched Ruff on the example assignment and bare handler. A second CLI write left the formatted file unchanged. A malformed function retained its SHA-256 digest after a requested write. A mixed directory with a stub, JSON and a virtual environment yielded only the stub for explicit Python formatting and linting.

A local comparison formatted the 438-line, 11,743-byte `httpx/_api.py` from HTTPX 0.28.1 via stdin. Prettiest returned the original file byte for byte. With one warmup and ten alternating process launches per tool, median elapsed time was 12.4 ms for Prettiest and 6.6 ms for Ruff 0.17.5. This measures startup plus formatting on one already-formatted file. Workspace throughput, peak memory and rule parity remain unmeasured in this batch.

The 25 November executable is `bin/python-2026-11-25/prettiest`. User verification remains pending. The 29 November upstream comparison suite covers the newer candidate.

On 29 November 2026 the stdio LSP candidate published E722 for an unsaved Python document and returned an assignment-spacing edit in the same document. Lint and formatting share one native parse per analysis. Syntax errors still suppress format edits.

The upstream comparison suite includes recorded Ruff E722 messages and ranges, file-level suppressions, an unsaved-buffer formatting and lint regression, and format comparisons using an HTTPX project file. See the [project comparisons](../../verification/upstream-project-comparison.md).
