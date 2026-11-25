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

# Generate proto code
generate: tools
    cd proto && buf generate
    cd pkg/testdata && buf generate buf.build/googleapis/googleapis
    cd pkg/testdata && buf generate --include-imports --exclude-path buf/validate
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
