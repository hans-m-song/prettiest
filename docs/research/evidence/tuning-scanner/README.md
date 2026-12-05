# End-to-end ARM64 scanner sweep

On Darwin ARM64, run from the repository root. Build the current native CLI as in [the preceding study](../resource-spikes/README.md). Pick a fresh temporary directory, then run:

```sh
CGO_ENABLED=0 python3 docs/research/evidence/tuning-scanner/build.py "$scratch"
python3 docs/research/evidence/tuning-scanner/check_outputs.py "$scratch"
```

The builds are overlays on the existing streaming string scanner. Both candidates stop at a quote, backslash, buffer end or the original 256-byte context-check boundary. Dual search uses the Go standard library twice. Fused search uses an ARM64 vector comparison against both characters per 16-byte load, followed by a scalar tail. Each of the five maximum window sizes is a separate executable. No CPU or GPU path was added to the product.

[Fixture paths](fixtures.json.in) use the repository root and the fixture directory from the preceding study. Generate expected bytes with original Prettier, as described in that study. Recreate the synthetic long-string fixture exactly using Python:

```python
import json
from pathlib import Path

value = "abcd" * 600 + 'a"' + chr(92) * 2 + "xy" * 24
members = ",".join(json.dumps(f"k{i}") + ":" + json.dumps(value) for i in range(200))
Path("long-strings.json").write_bytes(("{\n" + members + "\n}").encode())
```
 For each fixture create a case in [measure.py's format](../resource-spikes/measure.py), with baseline and ten commands of the form `env GOMAXPROCS=2 BINARY format --language json --stream`. Each launch reads the fixture on stdin and must produce the recorded status and the hash of the expected bytes. The sweep uses seven fresh launches after warmup; the three-arm repeat uses eleven. Raw data are in [scan-results.json](scan-results.json) and [confirm.json](confirm.json). The 242-input differential check compares complete stdout, stderr and exit against the baseline, including malformed input. It does not establish cross-platform behavior or exhaustive scanner equivalence.

For CPU attribution, build the Go command in this directory and run `GOMAXPROCS=2 profile combined.json combined.expected cpu.pprof`. It opens the original source file and runs the same jsonstream.Format core 40 times after warmup. Every rendered result is hashed and checked against Prettier. To reproduce the share attributed to framing strings, use `go tool pprof -top -cum -focus='objectScanner.*scanString' PROFILE_BINARY cpu.pprof`. This excludes staging input and publication by the CLI.
