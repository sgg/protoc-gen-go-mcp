# protoc-gen-go-mcp

Guidance for coding agents and contributors working in this repository.

Protoc plugin and runtime library that generate MCP (Model Context Protocol) tool bindings from gRPC service definitions. Targets `modelcontextprotocol/go-sdk` only. Hard fork of redpanda-data/protoc-gen-go-mcp.

## Build and test

```bash
just build       # go build ./...
just test        # go test -race ./...
just lint        # golangci-lint run
just generate    # regenerate test protos, golden *.pb.mcp.go, descriptors.binpb
just fmt         # gofumpt, excludes generated code
just vendor-protos   # re-fetch pkg/testdata/third_party from the BSR (pinned commits)
cd conformancetest && go test ./...   # offline per-provider schema checks (nested module)
```

`just generate` needs buf and Go but no network (it also copies proto/mcp/v1/annotations.proto into the test module; that copy is untracked): third-party protos (google/api/field_behavior, buf/validate) are vendored in `pkg/testdata/third_party/`. Protoc plugins and gofumpt are `tool` directives in go.mod (`go tool protoc-gen-go`, ...), so versions are pinned there. CI fails if `just generate` leaves a diff.

## Layout

```
cmd/protoc-gen-go-mcp/   plugin entry point
pkg/gen/                 descriptor-based library, independent of protoc
  schema.go              JSON schema generation
  toolname.go            (mcp.v1.tool_name) option handling and validation
  register.go            gen.RegisterService: dynamic registration from any ServiceDescriptor
pkg/generator/           protoc plugin: Go template output, delegates to pkg/gen
pkg/runtime/             used by generated and dynamic code
  handle.go              Handle / HandleMessage: the one decode -> call -> encode path
  transform.go           oneof discriminated-object codec (DecodeArguments, EncodeMessage)
  status.go, result.go   error and result helpers
  tool.go, extra_properties.go   Tool data type, Option/Config
pkg/mcpv1/               generated Go for proto/mcp/v1/annotations.proto
pkg/testdata/            test protos (proto/), generated code and descriptors.binpb (gen/)
internal/mcptest/        in-memory go-sdk client/server for tests
conformancetest/         nested module: schemas checked against provider rules
examples/gosdk/          runnable static example
```

## Design

- Generated code takes `*mcp.Server` and registers tools with the low-level `Server.AddTool`. go-sdk does not validate arguments for that API and panics on a missing or non-object top-level schema, so schemas are always forced to `"type":"object"`.
- All per-call logic lives in `runtime.HandleMessage`; generated handlers are one-line calls to `runtime.Handle`. Change behavior there, not in the template.
- Argument problems and handler errors are `IsError` tool results (`runtime.ErrorResult`, `runtime.StatusResult`), not protocol errors, so the model can self-correct. Error text is JSON `{code, message, details}`.
- Responses omit default-valued fields (`runtime.EncodeMessage` does not set `EmitDefaultValues`), so a `read_mask`-excluded field is absent, not a fake zero. Output schemas therefore carry no `required` (`SchemaOptions.OmitRequired`); `field_behavior` REQUIRED and `(buf.validate.oneof).required` are request-side.
- Oneofs are nested discriminated objects (`which` + member), rewritten by `runtime.DecodeArguments` before protojson. Providers reject top-level `anyOf`.
- Tool names follow the MCP spec (2026-07-28 tool-name rules: 1-128 chars of `A-Za-z0-9_.-`), not any LLM provider's rules. `(mcp.v1.tool_name)` if set, else the `naming` pattern (`fully_qualified` default: full proto name with `.` -> `_`; `service_method`: `Service_Method`; `method_only`: `Method`). The `.` -> `_` rewrite is the one provider accommodation kept: some providers reject dots. Invalid or over-long names are errors on both paths. All resolution lives in `gen.ToolNameForMethod`; duplicates are checked per service only. The `mcp.v1.tool_name` option (field 58800) must stay compatible with upstream: same field and type; our validation accepts a superset of upstream's.
- Golden test re-runs the generator in-process against compiled descriptors; no shell or buf at test time.

## Workflow

1. Edit protos or generator code.
2. `just generate`.
3. `just test` and `just lint`.

Existing files keep their original Apache-2.0 headers; new files don't need one.
