# Verify TypeScript inspection

Use `./bin/prettiest` from the checkout or `./prettiest` from the extracted
macOS arm64 package. The executable includes the TypeScript parser, grammar and
scanner. It can run these commands with an empty `PATH`.

```sh
printf '%s\n' 'type Maybe<T> = T | null;' 'const x: Maybe<number> = 42;' |
  ./bin/prettiest inspect --language typescript
```

Expect exit 0 and a `program` containing a `type_alias_declaration` and a
`lexical_declaration` with fields and byte spans.

```sh
printf '%s\n' 'const bad: = 1;' 'const later = 2;' |
  ./bin/prettiest inspect --language typescript --json
```

Expect exit 2 with a structured syntax diagnostic and both declarations in the
recovery tree. JSON output includes the source and uses zero-based row and
byte-column coordinates.

```sh
./bin/prettiest inspect --summary path/to/file.ts
./bin/prettiest capabilities --language typescript --json
```

The summary shows source bytes, node count and syntax diagnostic count.
Use a real TypeScript file with generics, comments and template literals.
The capability reports `"inspect":true` and `"format":false`. File extension
inference supports `.ts`, including `.d.ts`. TypeScript inspection parses
each input from scratch. `--incremental` and `--previous` apply to JSON.
