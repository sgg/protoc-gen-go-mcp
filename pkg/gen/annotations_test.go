package gen

import (
	"context"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	. "github.com/onsi/gomega"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"

	pggmcp "github.com/sgg/protoc-gen-go-mcp/pkg/pggmcp/v1alpha1"
	testdata "github.com/sgg/protoc-gen-go-mcp/pkg/testdata/gen/go/testdata"
	"github.com/sgg/protoc-gen-go-mcp/pkg/testdata/gen/go/testdata/testdatamcp"
)

func TestToolAnnotationsForMethod(t *testing.T) {
	tests := []struct {
		name string
		in   *pggmcp.ToolAnnotations
		want *mcp.ToolAnnotations
	}{
		{"absent", nil, nil},
		{"empty message", &pggmcp.ToolAnnotations{}, nil},
		{"read only", &pggmcp.ToolAnnotations{ReadOnlyHint: proto.Bool(true)}, &mcp.ToolAnnotations{ReadOnlyHint: true}},
		{"read only explicitly false", &pggmcp.ToolAnnotations{ReadOnlyHint: proto.Bool(false)}, &mcp.ToolAnnotations{}},
		{"destructive false is kept", &pggmcp.ToolAnnotations{DestructiveHint: proto.Bool(false)}, &mcp.ToolAnnotations{DestructiveHint: proto.Bool(false)}},
		{"destructive true", &pggmcp.ToolAnnotations{DestructiveHint: proto.Bool(true)}, &mcp.ToolAnnotations{DestructiveHint: proto.Bool(true)}},
		{"idempotent", &pggmcp.ToolAnnotations{IdempotentHint: proto.Bool(true)}, &mcp.ToolAnnotations{IdempotentHint: true}},
		{"title", &pggmcp.ToolAnnotations{Title: proto.String("Get Thing")}, &mcp.ToolAnnotations{Title: "Get Thing"}},
		{"empty title is unset", &pggmcp.ToolAnnotations{Title: proto.String("")}, nil},
		{
			"read only and idempotent",
			&pggmcp.ToolAnnotations{ReadOnlyHint: proto.Bool(true), DestructiveHint: proto.Bool(false), IdempotentHint: proto.Bool(true)},
			&mcp.ToolAnnotations{ReadOnlyHint: true, DestructiveHint: proto.Bool(false), IdempotentHint: true},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			g := NewWithT(t)
			sd := testServiceProto(t, "S", []methodSpec{{name: "M", annotations: tt.in}})
			got, err := ToolAnnotationsForMethod(sd.Methods().Get(0))
			g.Expect(err).NotTo(HaveOccurred())
			g.Expect(got).To(Equal(tt.want))
		})
	}
}

func TestToolAnnotationsForMethod_ReadOnlyDestructiveConflict(t *testing.T) {
	g := NewWithT(t)
	sd := testServiceProto(t, "S", []methodSpec{{name: "M", annotations: &pggmcp.ToolAnnotations{
		ReadOnlyHint: proto.Bool(true), DestructiveHint: proto.Bool(true),
	}}})
	method := sd.Methods().Get(0)

	_, err := ToolAnnotationsForMethod(method)
	g.Expect(err).To(MatchError(ContainSubstring("cannot both be true")))

	// The static generator path (ToolForMethod) surfaces it too.
	_, err = ToolForMethod(method, "", ToolNamingFullyQualified)
	g.Expect(err).To(MatchError(ContainSubstring("cannot both be true")))
}

// The dynamic path (RegisterService) and the generated static code must
// publish the same annotations, as seen by an MCP client.
func TestToolAnnotations_DynamicMatchesGenerated(t *testing.T) {
	g := NewWithT(t)
	sd := (&testdata.ToolNamingRequest{}).ProtoReflect().Descriptor().ParentFile().Services().ByName("ToolAnnotationsService")
	g.Expect(sd).NotTo(BeNil())

	cs := connectService(t, sd, func(context.Context, protoreflect.MethodDescriptor, proto.Message) (proto.Message, error) {
		return nil, nil
	}, RegisterServiceOptions{NewMessage: newTestMessage})
	dynamic := map[string]*mcp.ToolAnnotations{}
	for _, tool := range listTools(t, cs) {
		dynamic[tool.Name] = tool.Annotations
	}

	want := map[string]*mcp.ToolAnnotations{
		"testdata_ToolAnnotationsService_GetThing":    {ReadOnlyHint: true, Title: "Get Thing"},
		"testdata_ToolAnnotationsService_UpsertThing": {DestructiveHint: proto.Bool(false), IdempotentHint: true},
		"testdata_ToolAnnotationsService_DeleteThing": {DestructiveHint: proto.Bool(true), IdempotentHint: true},
		"testdata_ToolAnnotationsService_PlainThing":  nil,
	}
	g.Expect(dynamic).To(Equal(want))

	static := map[string]*mcp.ToolAnnotations{}
	for _, tool := range []interface {
		MCP() *mcp.Tool
	}{
		testdatamcp.ToolAnnotationsService_GetThingTool,
		testdatamcp.ToolAnnotationsService_UpsertThingTool,
		testdatamcp.ToolAnnotationsService_DeleteThingTool,
		testdatamcp.ToolAnnotationsService_PlainThingTool,
	} {
		m := tool.MCP()
		static[m.Name] = m.Annotations
	}
	g.Expect(static).To(Equal(want))
}
