# CSS grammar provenance

Prettiest obtains the standalone CSS grammar and scanner from
`github.com/odvcencio/gotreesitter` v0.57.0 (module source commit
`d8f15566820622a62ab33c035814c76497b695ea`). The packaged grammar blob has
SHA-256 `ac216cbb231ef051ea76e0e039e779a2a887bd94e4362f9894af901138e09426`.
GoTreeSitter's real-corpus seed manifest identifies the upstream
`tree-sitter/tree-sitter-css` input commit
`dda5cfc5722c429eaba1c910ca32c2c0c5bb1a3f`.

The upstream MIT license from that commit is retained in `LICENSE`. Product
formatting behavior is compared with the pinned Prettier 3.10.1 CSS printer at
`src/language-css/`. No upstream printer code is included in the binary.
