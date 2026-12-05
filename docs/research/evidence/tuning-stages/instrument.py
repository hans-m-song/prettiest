"""Insert stage timestamps into a temporary overlay of the native implementation."""

import json
import sys
from pathlib import Path

scratch = Path(sys.argv[1]).resolve()
replacements = {}
for file, language_call, parse_call, last in (
    (
        "internal/format/swift.go",
        "swiftgrammar.Language()",
        "parser.ParseStrict([]byte(source))",
        "\n\troot := tree.RootNode()",
    ),
    (
        "internal/python/python.go",
        "pythonGrammar.Language()",
        "parser.ParseStrict(source)",
        "\n\tdocument := &Document{",
    ),
):
    p = Path(file).resolve()
    s = p.read_text().replace("import (", 'import (\n "time"\n "os"', 1)
    s = s.replace(
        "language := " + language_call,
        "start := time.Now()\n language := "
        + language_call
        + "\n loaded := time.Now()",
        1,
    )
    s = s.replace(
        "tree, err := " + parse_call,
        "ready := time.Now()\n tree, err := " + parse_call + "\n parsed := time.Now()",
        1,
    )
    body = 'fmt.Fprintf(os.Stderr,"stages %d %d %d %d\\n",loaded.Sub(start),ready.Sub(loaded),parsed.Sub(ready),time.Since(parsed))'
    if file.endswith("swift.go"):
        s = s.replace(last, "\n defer func(){" + body + "}()" + last, 1)
    else:
        s = s.replace(last, "\n " + body + last, 1)
    dest = scratch / ("stage-" + p.name)
    dest.write_text(s)
    replacements[str(p)] = str(dest)
p = Path("internal/format/python.go").resolve()
s = (
    p.read_text()
    .replace("import (", 'import (\n "time"\n "os"', 1)
    .replace(
        "sourceBytes := document.Source",
        'started := time.Now()\n defer func(){fmt.Fprintf(os.Stderr,"print %d\\n",time.Since(started))}()\n sourceBytes := document.Source',
        1,
    )
)
dest = scratch / "stage-python-format.go"
dest.write_text(s)
replacements[str(p)] = str(dest)
(scratch / "stage-overlay.json").write_text(json.dumps({"Replace": replacements}))

p = Path("internal/python/lint.go").resolve()
s = p.read_text().replace("import (", 'import (\n "os"\n "fmt"\n "time"', 1)
start = "suppressedRows := make(map[int]struct{})"
s = s.replace(
    start,
    'start := time.Now()\n defer func(){fmt.Fprintf(os.Stderr, "rule %d\\n",time.Since(start))}()\n '
    + start,
    1,
)
dest = scratch / "lint-stage.go"
dest.write_text(s)
replacements[str(p)] = str(dest)
(scratch / "lint-stage.json").write_text(json.dumps({"Replace": replacements}))
