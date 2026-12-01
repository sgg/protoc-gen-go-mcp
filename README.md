# protoc-gen-go-mcp

A [Protocol Buffers](https://protobuf.dev) compiler plugin that generates [Model Context Protocol (MCP)](https://modelcontextprotocol.io) tool bindings for your gRPC services. It targets the official [modelcontextprotocol/go-sdk](https://github.com/modelcontextprotocol/go-sdk).

For each protobuf service it generates a `*.pb.mcp.go` file. Every unary RPC becomes an MCP tool whose input and output JSON Schemas come from the proto messages, so the model sees the schema, not your proto definitions. Generated handlers call either your gRPC server implementation in-process or a gRPC client, with no boilerplate.

> [!IMPORTANT]
> This is an opinionated fork of [redpanda-data/protoc-gen-go-mcp](https://github.com/redpanda-data/protoc-gen-go-mcp)

## Usage

### Generate code

Add the plugin to `buf.gen.yaml` next to the standard Go and gRPC plugins:

```yaml
plugins:
  - local: ["go", "run", "github.com/sgg/protoc-gen-go-mcp/cmd/protoc-gen-go-mcp@latest"]
    out: ./gen/go
    opt: paths=source_relative
```

Generated code goes in a sub-package named `<package>mcp` (change it with the `package_suffix` option), and imports your `*.pb.go` package:

```
gen/go/testdata/
  test_service.pb.go
  testdatamcp/
    test_service.pb.mcp.go
```

### Serve tools

```go
s := mcp.NewServer(&mcp.Implementation{Name: "my-server", Version: "1.0.0"}, nil)

// In-process: your gRPC server implementation handles the calls.
testdatamcp.RegisterTestServiceHandler(s, &myServiceImpl)

// Or forward every tool call to a gRPC client.
testdatamcp.ForwardToTestServiceClient(s, myGRPCClient)

err := s.Run(ctx, &mcp.StdioTransport{})
```

`examples/gosdk` is a runnable version.

### Options

Both functions take `runtime.Option`s:

- `runtime.WithNamePrefix("postgres")` registers tools as `postgres_<name>`, so the same service can be registered several times.
- `runtime.WithToolFilter(func(name string) bool)` registers only tools the function accepts. It sees the final name, after the prefix.
- `runtime.WithExtraProperties(runtime.ExtraProperty{Name: "base_url", Description: "...", Required: true, ContextKey: myKey{}})` adds string properties to every tool's schema. Their values are put in the handler's `context.Context` under `ContextKey` and removed from the arguments before the request is decoded, so a name that matches a proto field does not reach the request.

### Tool names

The `naming` plugin option chooses how names are derived (`opt: naming=service_method` in `buf.gen.yaml`, or `--go-mcp_opt=naming=service_method` with protoc):

| `naming` | `testdata.TestService.CreateItem` becomes |
|---|---|
| `fully_qualified` (default) | `testdata_TestService_CreateItem` |
| `service_method` | `TestService_CreateItem` |
| `method_only` | `CreateItem` |

Names follow the [MCP tool-name rules](https://modelcontextprotocol.io/specification/2026-07-28/server/tools#tool-names): 1 to 128 characters of `A-Z a-z 0-9 _ - .`, case-sensitive.

* The `mcp.v1.tool_name` option can be used to specify tool names for RPCs.
* Dervied names replace dots with underscores.
* Names that don't adhere to the spec will fail at generation time.

Duplicate names are only detected within one service. With `service_method` or `method_only`, two services can produce the same name, and go-sdk silently replaces a tool registered twice, so services registered on the same server must not collide (or use `runtime.WithNamePrefix`).

To publish a method under a stable name, set the `(mcp.v1.tool_name)` option (`proto/mcp/v1/annotations.proto`):

```proto
import "mcp/v1/annotations.proto";

rpc GetEquityResearchReport(Request) returns (Response) {
  option (mcp.v1.tool_name) = "get_equity_research_report";
}
```

The option takes precedence over the `naming` pattern and must itself follow the MCP tool-name rules above. Generation fails on an invalid value and on a duplicate name within one service; `gen.RegisterService` returns an error for both.

### Dynamic registration

`gen.RegisterService` registers any `protoreflect.ServiceDescriptor` at runtime, with no generated code (a gateway or proxy that only has a descriptor set):

```go
err := gen.RegisterService(s, serviceDescriptor, func(ctx context.Context, m protoreflect.MethodDescriptor, req proto.Message) (proto.Message, error) {
    // forward to your backend
}, gen.RegisterServiceOptions{})
```

`RegisterServiceOptions.NamePrefix` joins with `_` like `runtime.WithNamePrefix`; `RegisterService` returns an error if a prefixed name breaks the MCP rules (generated code can't return one, and go-sdk only logs it). `RegisterServiceOptions.Naming` takes the same patterns as the plugin option (`gen.ToolNamingServiceMethod`, ...). `RegisterService` returns an error, registering nothing, if two methods resolve to the same tool name or a `(mcp.v1.tool_name)` is invalid.

Messages are `dynamicpb` unless you supply `NewMessage`.

## Errors

When a handler or forwarded client returns an error, the tool result has `isError: true` and its text is JSON:

```json
{"code": "NOT_FOUND", "message": "no such item", "details": [{"@type": "type.googleapis.com/google.rpc.BadRequest", "...": "..."}]}
```

`code` is the `google.rpc.Code` name (`UNKNOWN` when the error carries no gRPC status). `message` keeps the full text of wrapped errors. `details` holds each status detail as protojson, or just its `@type` when the type is not linked into the binary. Problems with the call arguments (not a JSON object, wrong types, a malformed oneof) are also error results, so the model can correct itself.

## Proto to JSON Schema

| Proto | JSON Schema |
|---|---|
| `double`, `float` | `number` |
| 32-bit integers | `integer` |
| 64-bit integers | `string` (JSON cannot hold them exactly) |
| `bool`, `string` | `boolean`, `string` |
| `bytes` | `string`, base64 |
| `enum` | `string` with the value names |
| `map<K, V>` | `object` whose values follow the value schema |
| nested message | nested `object` |
| `Timestamp`, `Duration` | `string` (date-time, duration pattern) |
| `Struct`, `Value`, `ListValue` | `object`, any value, `array` |
| `Any` | `object` with `@type` and `value` |
| wrapper types | nullable scalar |

A `oneof` is a nested object keyed by the oneof name. Its `which` property names the chosen field, in an enum, and only that field is set. The wrapper is rewritten into the protojson shape before decoding, and responses are wrapped the same way. This keeps the top-level schema a plain `object`, because providers reject a top-level `anyOf`.

Fields with `(google.api.field_behavior) = REQUIRED` are listed in `required`. [buf.validate](https://buf.build/bufbuild/protovalidate) string, numeric and format rules become the matching JSON Schema keywords (`format`, `pattern`, `minLength`, `minimum`, ...).

Self-referencing messages expand 3 levels deep. Beyond that a field becomes a string holding a JSON-encoded object, which the runtime parses back before decoding.

Leading proto comments become descriptions: a method's becomes the tool description, and those on messages, fields, and oneofs become the schema's `description`. A comment comes before any note the generator adds (oneof usage, recursion placeholder, well-known-type hint), and a message-typed field's comment comes before the message's comment. Enum value comments are not used: JSON Schema has no per-value description. `buf:lint` and `@ignore-comment` lines are stripped. `gen.RegisterService` reads the same comments from the descriptors' `SourceCodeInfo`. Descriptors embedded by protoc-gen-go have that stripped, so it gets none unless it is given a descriptor set built with source info (`buf build`, `protoc --include_source_info`) or a `CommentProvider`.

## Limitations

- Only unary RPCs become tools. Streaming methods are skipped; a service with no unary methods gets empty interfaces and Register functions.
- A request or response that is a well-known type with no JSON object form (`Timestamp`, `Duration`, `FieldMask`, `Value`, `ListValue`, and the wrapper types such as `StringValue`) is rejected at generation time, and by `gen.RegisterService`, because MCP tool arguments and results must be objects. Wrap the value in a message. `Empty`, `Struct` and `Any` are fine.
- Interceptors are bypassed when you register a service implementation directly.
- A oneof member named `which` is rejected at generation time because it collides with the discriminator.
- Recursive messages lose field-level detail beyond 3 levels.

## Development

Needs Go, [buf](https://buf.build), [just](https://github.com/casey/just) and [golangci-lint](https://golangci-lint.run).

```bash
just build      # go build ./...
just test       # go test -race ./...
just lint       # golangci-lint run
just generate   # regenerate test protos, golden *.pb.mcp.go files and descriptors.binpb
just fmt        # gofumpt (excludes generated code)
just vendor-protos  # re-fetch vendored third-party protos (needs network)
```

Schema checks against the OpenAI, Anthropic and Google tool-schema rules live in a separate module: `cd conformancetest && go test ./...`.

The golden test (`pkg/generator/golden_test.go`) re-runs the generator in-process and compares it with the checked-in `*.pb.mcp.go` files. To cover a new case, add a `.proto` under `pkg/testdata/proto/testdata/`, add it to `goldenProtoFiles`, and run `just generate`.
