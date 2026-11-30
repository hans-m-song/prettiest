# Upstream formatting fixtures

Each manifest row names a language, input file, expected file, and upstream oracle. `upstream_test.go` runs Prettiest against the recorded upstream output and checks a second pass for idempotence. The Go tests do not invoke external formatters, so they run offline and do not depend on a local toolchain beyond Go.

Golden files were generated from these upstream versions on 29 November 2026:

| Tool | Version | Languages |
| --- | --- | --- |
| Prettier | 3.10.1 | JSON, TypeScript, CSS, Markdown, HTML, JSX, YAML, and the quoted Ansible YAML example |
| Ruff | 0.17.5 | Python formatting and the HTTPX 0.28.1 `_api.py` project fixtures |
| Terraform | 1.15.8 | HCL/Terraform configuration |
| gofmt | Go 1.27.1 | Go source |
| swift-format | 6.4.4 | Swift source |
| Taplo | 0.10.0 | TOML |

The oracle commands read each input from stdin. Prettier uses the corresponding `--parser` value (`babel` for JSX). The live runner isolates configuration with `--no-config --no-editorconfig` for Prettier and `format --isolated --stdin-filename fixture.py -` for Ruff. Terraform uses `fmt -`. `gofmt` reads stdin directly. Swift uses `swift-format format --configuration '{}' -`. Taplo uses `format --no-auto-config -`.

The HTTPX input is from the upstream 0.28.1 source release. Its MIT license is included beside the fixtures under `httpx-0.28.1/LICENSE.md`. The baseline case is already formatted. The changed counterpart alters spacing around the `__all__` assignment operator and one list comma; Ruff 0.17.5 and Prettiest both restore the complete original bytes, which are shared as the expected output. This gives the large realistic project fixture both unchanged-throughput and changed-input coverage. The other fixtures deliberately require a formatting change and cover only syntax supported by the current Prettiest formatter slices.

The Go benchmark consumes the same manifest and measures Prettiest's in-process parse and formatting time, allocations, and bytes per second. `scripts/benchmark-upstream.py` validates the checked-in oracle against the live upstream tools and the Prettiest CLI before timing either process. Its timings include process startup, stdin transport, formatting, and stdout capture. These measurement boundaries differ and should be reported separately.
