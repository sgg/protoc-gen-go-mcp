package generator

import (
	"context"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	. "github.com/onsi/gomega"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/reflect/protoregistry"

	"github.com/sgg/protoc-gen-go-mcp/internal/mcptest"
	"github.com/sgg/protoc-gen-go-mcp/pkg/gen"
	testdata "github.com/sgg/protoc-gen-go-mcp/pkg/testdata/gen/go/testdata"
	testdatamcp "github.com/sgg/protoc-gen-go-mcp/pkg/testdata/gen/go/testdata/testdatamcp"
)

// go-sdk's low-level AddTool panics when a tool has no schema or its top-level
// schema type is not "object". Registering every generated service on a real
// server proves none of the generated tools trips that.
func TestAllGeneratedToolsRegister(t *testing.T) {
	g := NewWithT(t)

	s := mcptest.Connect(t, func(srv *mcp.Server) {
		testdatamcp.RegisterTestServiceHandler(srv, testdata.UnimplementedTestServiceServer{})
		testdatamcp.RegisterEdgeCaseServiceHandler(srv, testdata.UnimplementedEdgeCaseServiceServer{})
		testdatamcp.RegisterToolNamingServiceHandler(srv, testdata.UnimplementedToolNamingServiceServer{})
	})

	want := map[string]bool{}
	for _, name := range []protoreflect.FullName{"testdata.TestService", "testdata.EdgeCaseService", "testdata.ToolNamingService"} {
		d, err := protoregistry.GlobalFiles.FindDescriptorByName(name)
		g.Expect(err).ToNot(HaveOccurred())
		sd := d.(protoreflect.ServiceDescriptor)
		for i := 0; i < sd.Methods().Len(); i++ {
			m := sd.Methods().Get(i)
			if m.IsStreamingClient() || m.IsStreamingServer() {
				continue
			}
			name, err := gen.ToolNameForMethod(m, gen.ToolNamingFullyQualified)
			g.Expect(err).ToNot(HaveOccurred())
			want[name] = true
		}
	}
	g.Expect(want).ToNot(BeEmpty())

	res, err := s.ListTools(context.Background(), nil)
	g.Expect(err).ToNot(HaveOccurred())
	got := map[string]bool{}
	for _, tool := range res.Tools {
		got[tool.Name] = true
		g.Expect(tool.InputSchema).ToNot(BeNil(), tool.Name)
		g.Expect(tool.OutputSchema).ToNot(BeNil(), tool.Name)
	}
	g.Expect(got).To(Equal(want))
}
