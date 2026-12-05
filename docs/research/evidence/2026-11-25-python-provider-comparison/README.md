# Python provider comparison evidence

Research run date: 25 November 2026. This archive contains the provider LSP harness, the two-file local probe, pinned configuration, and raw observations. It does not include the upstream httpx source checkout or provider binaries.

## Source workspace

The workspace was the codeload archive of encode/httpx tag 0.28.1:

- Download: https://codeload.github.com/encode/httpx/tar.gz/refs/tags/0.28.1
- SHA-256: 61fe412dd34b6d95197feb9dbfb6a6e2c749197b67287b2f75925ec257bb41ae

The local project root at run time was /Volumes/Data/tmp/prettiest-python-provider-comparison-20261125/httpx-0.28.1. The scratch venv used CPython 3.14.8 and editable-installed httpx with its runtime dependencies. The exact local results are in results.json and in the adjacent machine-readable evidence file.

## Tools used

- Ruff 0.17.4, native executable from the uv cache
- ty 0.0.107, native executable from the uv cache
- Pyrefly 1.5.0, native executable from the uv cache
- Pyright 1.1.414, npm package launched with Node 24.19.0
- Same project venv/interpreter for each type server. Provider-specific configs are included under probe-fixture.

The exact executable paths in run_provider_comparison.py refer to this machine’s scratch caches. For a fresh host, install the same pinned versions and update those constants. The script’s one run per provider is a bounded LSP smoke probe, not a benchmark suite. The output JSON records the exact observed values and limitations.

## Reproducing

1. Download and unpack the pinned httpx archive above, then verify its SHA-256.
2. In the extracted project root, create a Python 3.14.8 venv and install the project editable with runtime dependencies:
   - uv venv --python <python-3.14.8> .venv
   - uv pip install --python .venv/bin/python -e .
3. Copy the contents of probe-fixture into that project root.
4. Copy run_provider_comparison.py and pyrefly_update_probe.py from this archive into the project root.
5. Install the exact provider versions using uv/npm and update the executable paths in run_provider_comparison.py for the local cache locations.
6. Run python3 run_provider_comparison.py from the extracted project root. The script writes results to /Volumes/Data/tmp/prettiest-python-provider-comparison-20261125/results.json.
7. Run pyrefly_update_probe.py from the same root to reproduce the focused Pyrefly incremental-edit observation. pyright-cli.json is the separate Pyright CLI diagnostic output from the same fixture.

The LSP probe opens provider and consumer buffers, asks hover and definition, and changes only the provider buffer. The follow-up changes the annotation through a proper incremental range while leaving disk content unchanged. It records server responses and does not edit Prettiest source or configure an editor.
