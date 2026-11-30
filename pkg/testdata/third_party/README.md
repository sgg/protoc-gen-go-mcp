# Vendored third-party protos

Copied unmodified from the Buf Schema Registry so `just generate` needs no
network. Refresh with `just vendor-protos`; the pinned commits are in the
justfile.

| Directory | Source | Files used |
|---|---|---|
| `googleapis/` | buf.build/googleapis/googleapis (Apache-2.0) | `google/api/field_behavior.proto` |
| `protovalidate/` | buf.build/bufbuild/protovalidate (Apache-2.0) | `buf/validate/validate.proto` |

These files are inputs only. Go code for them comes from the published
packages (`google.golang.org/genproto`, `buf.build/gen/go/bufbuild/protovalidate`),
so their `go_package` options are not rewritten.
