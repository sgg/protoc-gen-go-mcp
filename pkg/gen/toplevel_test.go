package gen

import (
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/sgg/protoc-gen-go-mcp/internal/mcptest"
	"github.com/sgg/protoc-gen-go-mcp/internal/protofixture"
)

func TestValidateMethodTypes(t *testing.T) {
	for _, tc := range []struct{ service, wantErr string }{
		{"ObjectOK", ""},
		{"TimestampRequest", "request type google.protobuf.Timestamp"},
		{"StringValueResponse", "response type google.protobuf.StringValue"},
		{"ValueRequest", "google.protobuf.Value"},
		{"ListValueRequest", "google.protobuf.ListValue"},
	} {
		t.Run(tc.service, func(t *testing.T) {
			sd := protofixture.Service(t, "wkt_types.proto", tc.service)
			err := ValidateMethodTypes(sd.Methods().Get(0))
			switch {
			case tc.wantErr == "" && err != nil:
				t.Fatalf("unexpected error: %v", err)
			case tc.wantErr != "" && (err == nil || !strings.Contains(err.Error(), tc.wantErr)):
				t.Fatalf("error = %v, want containing %q", err, tc.wantErr)
			}
		})
	}
}

// Neither case may leave tools on the server: the first is rejected as a
// whole, the second has only streaming methods, which are skipped.
func TestRegisterService_RegistersNothing(t *testing.T) {
	for _, tc := range []struct {
		name, file, service, wantErr string
	}{
		{"top-level well-known type", "wkt_types.proto", "TimestampRequest", "google.protobuf.Timestamp"},
		{"streaming only", "streaming_only.proto", "Stream", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			sd := protofixture.Service(t, tc.file, tc.service)
			var err error
			session := mcptest.Connect(t, func(s *mcp.Server) {
				err = RegisterService(s, sd, nil, RegisterServiceOptions{})
			})
			switch {
			case tc.wantErr == "" && err != nil:
				t.Fatalf("unexpected error: %v", err)
			case tc.wantErr != "" && (err == nil || !strings.Contains(err.Error(), tc.wantErr)):
				t.Fatalf("error = %v, want containing %q", err, tc.wantErr)
			}
			if tools := listTools(t, session); len(tools) != 0 {
				t.Errorf("got %d tools, want none", len(tools))
			}
		})
	}
}
