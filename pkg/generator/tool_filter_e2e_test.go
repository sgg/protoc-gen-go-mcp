package generator

import (
	"context"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	. "github.com/onsi/gomega"

	"github.com/sgg/protoc-gen-go-mcp/internal/mcptest"
	"github.com/sgg/protoc-gen-go-mcp/pkg/runtime"
	testdatamcp "github.com/sgg/protoc-gen-go-mcp/pkg/testdata/gen/go/testdata/testdatamcp"
)

// registeredToolNames registers the TestService handler with opts on a real
// server and returns the names the client sees via tools/list.
func registeredToolNames(t *testing.T, opts ...runtime.Option) []string {
	t.Helper()
	s := mcptest.Connect(t, func(srv *mcp.Server) {
		testdatamcp.RegisterTestServiceHandler(srv, &fullTestServer{}, opts...)
	})
	res, err := s.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatalf("ListTools: %v", err)
	}
	names := make([]string, 0, len(res.Tools))
	for _, tool := range res.Tools {
		names = append(names, tool.Name)
	}
	return names
}

// TestGeneratedHandlerToolFilter verifies that WithToolFilter drops filtered
// tools at registration time and that the filter is matched against the
// generated tool descriptors' names.
func TestGeneratedHandlerToolFilter(t *testing.T) {
	g := NewWithT(t)

	excluded := map[string]bool{
		testdatamcp.TestService_CreateItemTool.Name: true,
	}

	names := registeredToolNames(t, runtime.WithToolFilter(func(toolName string) bool {
		return !excluded[toolName]
	}))

	g.Expect(names).To(ConsistOf(
		testdatamcp.TestService_GetItemTool.Name,
		testdatamcp.TestService_ProcessWellKnownTypesTool.Name,
		testdatamcp.TestService_TestValidationTool.Name,
	))
}

// TestGeneratedHandlerToolFilter_AfterNamePrefix verifies that the filter
// observes the final tool name, i.e. after WithNamePrefix is applied.
func TestGeneratedHandlerToolFilter_AfterNamePrefix(t *testing.T) {
	g := NewWithT(t)

	var seen []string
	names := registeredToolNames(t,
		runtime.WithNamePrefix("primary"),
		runtime.WithToolFilter(func(toolName string) bool {
			seen = append(seen, toolName)
			return toolName == "primary_"+testdatamcp.TestService_GetItemTool.Name
		}),
	)

	g.Expect(seen).To(ConsistOf(
		"primary_"+testdatamcp.TestService_CreateItemTool.Name,
		"primary_"+testdatamcp.TestService_GetItemTool.Name,
		"primary_"+testdatamcp.TestService_ProcessWellKnownTypesTool.Name,
		"primary_"+testdatamcp.TestService_TestValidationTool.Name,
	))
	g.Expect(names).To(ConsistOf("primary_" + testdatamcp.TestService_GetItemTool.Name))
}

// TestGeneratedHandlerNoFilter verifies that omitting WithToolFilter keeps
// the previous behavior: every tool is registered.
func TestGeneratedHandlerNoFilter(t *testing.T) {
	g := NewWithT(t)

	g.Expect(registeredToolNames(t)).To(ConsistOf(
		testdatamcp.TestService_CreateItemTool.Name,
		testdatamcp.TestService_GetItemTool.Name,
		testdatamcp.TestService_ProcessWellKnownTypesTool.Name,
		testdatamcp.TestService_TestValidationTool.Name,
	))
}
