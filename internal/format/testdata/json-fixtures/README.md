# Static JSON formatter fixtures

Each input is compared byte for byte with its static expected text.
The truncated and comment cases use the input file as the expected text,
following the accepted malformed-input preservation behavior. Fixture
benchmarks verify the same expectation before measuring formatting and
reporting throughput and allocations.
Inputs and expected outputs use a `.txt` suffix to stay out of recursive
source formatting.

| Fixture | Source | Input bytes |
| --- | --- | ---: |
| `lexical` | Local sample for duplicate keys, number normalization and raw escapes | 118 |
| `layout` | Local sample for Unicode width, grouping, numeric fill and blank lines | 152 |
| `truncated` | Local sample with an unfinished array | 16 |
| `comment` | Local sample with a comment outside RFC 8259 JSON | 71 |
| `tree-sitter-web-lock` | Tree-sitter `3fb7be49145acfb07e33b61ed5689e2b6771b2e9`, `lib/binding_web/package-lock.json` | 124,947 |
| `npm-cli-lock` | npm CLI `v12.2.2`, `package-lock.json` | 437,638 |

The upstream inputs are unchanged copies. Their license notices are stored
beside them. Their SHA-256 digests are:

- Tree-sitter `f97752c2de516e0b6b4fb32137713b25b4d9f4f45d6a185e2cac610dcd6b97b2`.
- npm CLI `7342befe648253ff5d5edd1dc69229901fcdd631bb190c57b9e16b1fe9d07284`.

[Tree-sitter input](https://github.com/tree-sitter/tree-sitter/blob/3fb7be49145acfb07e33b61ed5689e2b6771b2e9/lib/binding_web/package-lock.json)
· [npm CLI input](https://github.com/npm/cli/blob/v12.2.2/package-lock.json)

The valid expected files were produced by the pinned Prettier 3.10.1
using its ordinary `json` parser and built-in options:

```sh
node /path/to/prettier/bin/prettier.cjs --no-config --no-editorconfig --parser json < input.json.txt > want.json.txt
```

The test runner reads these files directly. Once Go dependencies are
cached, the tests and benchmarks run offline without Prettier or Node.

From the repository root:

```sh
CGO_ENABLED=0 go test ./internal/format -run '^TestJSONTextFixtures$'
CGO_ENABLED=0 go test ./internal/format -run '^$' -bench '^BenchmarkJSONTextFixtures$' -benchmem -benchtime=250ms -count=3
```

In the 21 November 2026 run on macOS arm64 (Apple M4, Go 1.27.1), the
median in-process results were 26.3 ms and 42.2 MiB allocated per operation
for the 125 KB Tree-sitter input, and 111.7 ms and 205.7 MiB for the
438 KB npm input. File reads and the preflight byte comparison are
outside the timed loop. Allocated bytes are cumulative per operation.
