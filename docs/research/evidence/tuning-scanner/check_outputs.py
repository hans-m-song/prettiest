import json
import random
import subprocess
import sys
from pathlib import Path

d = Path(sys.argv[1])
control = Path("bin/resource-spikes/prettiest").resolve()
binaries = [d / f"fused-{w}" for w in (16, 32, 64, 128, 256)]
rng = random.Random(456)
inputs = set()
for n in [
    0,
    1,
    7,
    8,
    15,
    16,
    17,
    31,
    32,
    33,
    63,
    64,
    65,
    127,
    128,
    129,
    255,
    256,
    257,
    4095,
    4096,
    4097,
]:
    for tail in (b'"', b'\\\\"', b'\\"q"', b"\\", b'\xff"', b'\x01"', b'\\u0041"'):
        inputs.add(b'{"x":"' + b"x" * n + tail + b"}")
for _ in range(45):
    source = (
        b'{"x":'
        + json.dumps(
            "".join(
                rng.choice('abcdefghijklmnopqrstuvwxyz"\\')
                for _ in range(rng.randrange(1, 420))
            )
        ).encode()
        + b"}"
    )
    inputs.add(source)
    inputs.add(source[: rng.randrange(len(source))])


def run(binary, source):
    q = subprocess.run(
        [binary, "format", "--stream", "--language", "json"],
        input=source,
        check=False,
        capture_output=True,
    )
    return (q.returncode, q.stdout, q.stderr)


for s in sorted(inputs):
    ref = run(control, s)
    for b in binaries:
        if run(b, s) != ref:
            raise ValueError((b, s))
print(
    len(inputs),
    "distinct inputs, each at 5 SIMD windows, full status/stdout/stderr agree",
)
