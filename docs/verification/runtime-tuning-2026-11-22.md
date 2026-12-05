# Verify Prettiest runtime flags

Put the flags before the command. They apply to the Prettiest process.

```sh
./bin/prettiest --gc-percent 400 --memory-limit 512MiB format --stream package-lock.json
./bin/prettiest --gc-percent 400 --memory-limit 512MiB lsp
```

These values are examples. The GC target is a nonnegative integer or
`off`. The memory limit is a positive number of bytes or uses one of
`B`, `KiB`, `MiB`, `GiB`, `TiB`. Use `off` to remove the memory
limit. Omitted flags use the Go runtime defaults or environment. An
explicit flag overrides the corresponding environment setting.

The memory limit is a soft budget for the Go runtime. Editor memory
and other processes are outside that budget. With the GC target set
to `off`, the memory budget can still trigger collection. [Go GC guide](https://go.dev/doc/gc-guide)

## Output check

Run these commands from the checkout. The formatter exits 1 when it
changes the output.

```sh
fixture=internal/format/testdata/json-fixtures/npm-cli-lock
result=$(mktemp)
./bin/prettiest --gc-percent 400 --memory-limit 512MiB format --stream --language json "$fixture/input.json.txt" > "$result" || [ "$?" -eq 1 ]
cmp "$result" "$fixture/want.json.txt"
./bin/prettiest --gc-percent nope format --help
./bin/prettiest --memory-limit 5MB lsp
```

Expect the comparison to be silent and both invalid invocations to exit 2.
The existing editor and formatter options use their normal command syntax.
