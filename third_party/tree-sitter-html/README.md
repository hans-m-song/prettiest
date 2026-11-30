# HTML grammar provenance

Prettiest obtains its standalone HTML grammar and scanner from
`github.com/odvcencio/gotreesitter` v0.57.0 (module source commit
`d8f15566820622a62ab33c035814c76497b695ea`). The packaged HTML grammar blob
has SHA-256 `76d3d788ec44b5eaeaa0b3b0069bf52ffc4b125791059ff743301b9938dffd3d`.
GoTreeSitter's real-corpus seed manifest identifies the upstream
`tree-sitter/tree-sitter-html` input commit
`73a3947324f6efddf9e17c0ea58d454843590cc0`.

The upstream MIT license from that commit is retained in `LICENSE`. HTML
printing is referenced to the pinned Prettier 3.10.1 HTML printer. This project
does not include upstream printer code.
