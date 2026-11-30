default:
    @just --list

# Build everything
build:
    go build ./...

# Run all tests
test:
    go test -race ./...

# Lint code
lint:
    golangci-lint run

# Build the pinned protoc plugins into .bin (protoc-gen-go comes from go.mod)
tools:
    GOBIN=$PWD/.bin go install google.golang.org/protobuf/cmd/protoc-gen-go
    GOBIN=$PWD/.bin go install google.golang.org/grpc/cmd/protoc-gen-go-grpc@v1.5.1

# Re-fetch the vendored third-party protos in pkg/testdata/third_party from the
# BSR at the pinned commits. Needs network; `just generate` does not.
vendor-protos:
    rm -rf pkg/testdata/third_party/googleapis pkg/testdata/third_party/protovalidate
    buf export buf.build/googleapis/googleapis:61b203b9a9164be9a834f58c37be6f62 --path google/api/field_behavior.proto -o pkg/testdata/third_party/googleapis
    buf export buf.build/bufbuild/protovalidate:52f32327d4b045a79293a6ad4e7e1236 -o pkg/testdata/third_party/protovalidate

# Generate proto code
generate: tools
    cd proto && buf generate
    # The test module cannot depend on the sibling proto/ module, so it gets a
    # generated copy of the annotations (untracked, never edit it).
    mkdir -p pkg/testdata/proto/mcp/v1
    cp proto/mcp/v1/annotations.proto pkg/testdata/proto/mcp/v1/annotations.proto
    cd pkg/testdata && buf generate --exclude-path buf/validate --exclude-path google/api
    rm -rf pkg/testdata/gen/go/buf/
    rm -rf pkg/testdata/gen/go/mcp/
    cd pkg/testdata && buf build -o gen/descriptors.binpb --exclude-path buf/validate
    go run mvdan.cc/gofumpt@v0.9.2 -l -w pkg/mcpv1/ pkg/testdata/

# Install binary to GOPATH/bin
install:
    go install ./cmd/protoc-gen-go-mcp

# Format code (excludes generated protobuf files)
fmt:
    find . -name '*.go' -not -path './pkg/testdata/gen/*' | xargs go run mvdan.cc/gofumpt@v0.9.2 -l -w
