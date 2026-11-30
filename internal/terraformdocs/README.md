# Terraform provider schema catalog

`Open(path)` indexes a JSON document produced by `terraform providers schema
-json`. The catalog recognizes resource and data source schemas for every
provider address in that document, including private registry hosts. It does
not execute Terraform, access the network, or choose or refresh the input file.
The caller owns the trusted cache path and its invalidation policy.

The index stores byte ranges for individual schema blocks instead of decoding
and retaining the full provider schema. `Lookup` and `SchemaCandidates` read and
decode only the requested resource or data source type. A catalog has no
mutable shared state and can be used concurrently. Reopen it after the source
file is replaced or rewritten; lookups stop returning schema data if the file
identity, size, or modification time changes.

`Open` rejects symlinks, nonregular files, empty files, and files larger than
128 MiB. A single indexed type block is limited to 8 MiB; larger type blocks
are omitted while the remaining catalog stays usable. Provider and type counts
and JSON nesting are also bounded. Invalid JSON and documents without a
`provider_schemas` object return an error.

```go
catalog, err := terraformdocs.Open(schemaPath)
if err != nil {
	return err
}

summary := catalog.Lookup("registry.example.com/acme/network", "resource", "network_route", nil)
arguments := catalog.SchemaCandidates("acme/network", "resource", "network_route", nil)
```

Public registry addresses with and without the `registry.terraform.io/` prefix
match the same schema entry. Other host, namespace, and type components are
matched as a case-insensitive canonical provider address. A lookup for an
unknown provider, type, or path returns no documentation or candidates so the
caller can preserve its ordinary registry-link behavior.
