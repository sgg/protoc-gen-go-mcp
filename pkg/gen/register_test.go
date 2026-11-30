package gen

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	. "github.com/onsi/gomega"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/reflect/protoregistry"
	"google.golang.org/protobuf/types/dynamicpb"

	"github.com/sgg/protoc-gen-go-mcp/internal/mcptest"
	"github.com/sgg/protoc-gen-go-mcp/pkg/runtime"
	testdata "github.com/sgg/protoc-gen-go-mcp/pkg/testdata/gen/go/testdata"
)

// newTestMessage creates proto messages from descriptors using the test types.
// In real usage, users would use dynamicpb or their own generated types.
func newTestMessage(md protoreflect.MessageDescriptor) proto.Message {
	switch string(md.FullName()) {
	case "testdata.CreateItemRequest":
		return &testdata.CreateItemRequest{}
	case "testdata.CreateItemResponse":
		return &testdata.CreateItemResponse{}
	case "testdata.GetItemRequest":
		return &testdata.GetItemRequest{}
	case "testdata.GetItemResponse":
		return &testdata.GetItemResponse{}
	case "testdata.ProcessWellKnownTypesRequest":
		return &testdata.ProcessWellKnownTypesRequest{}
	case "testdata.ProcessWellKnownTypesResponse":
		return &testdata.ProcessWellKnownTypesResponse{}
	case "testdata.TestValidationRequest":
		return &testdata.TestValidationRequest{}
	case "testdata.TestValidationResponse":
		return &testdata.TestValidationResponse{}
	default:
		// Fall back to dynamic messages for unknown types
		return dynamicpb.NewMessage(md)
	}
}

// connectService registers sd on a real go-sdk server and returns a client
// session connected to it.
func connectService(t *testing.T, sd protoreflect.ServiceDescriptor, handler Handler, opts RegisterServiceOptions) *mcp.ClientSession {
	t.Helper()
	return mcptest.Connect(t, func(s *mcp.Server) {
		if err := RegisterService(s, sd, handler, opts); err != nil {
			t.Fatalf("RegisterService: %v", err)
		}
	})
}

func listTools(t *testing.T, s *mcp.ClientSession) []*mcp.Tool {
	t.Helper()
	res, err := s.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatalf("ListTools: %v", err)
	}
	return res.Tools
}

func testServiceDescriptor() protoreflect.ServiceDescriptor {
	file := (&testdata.CreateItemRequest{}).ProtoReflect().Descriptor().ParentFile()
	return file.Services().ByName("TestService")
}

func TestRegisterService_OutputSchemaAndStructuredContent(t *testing.T) {
	g := NewWithT(t)

	handler := func(ctx context.Context, method protoreflect.MethodDescriptor, req proto.Message) (proto.Message, error) {
		if string(method.Name()) != "GetItem" {
			return newTestMessage(method.Output()), nil
		}
		return &testdata.GetItemResponse{
			Item: &testdata.Item{Id: req.(*testdata.GetItemRequest).Id, Name: "found"},
		}, nil
	}
	s := connectService(t, testServiceDescriptor(), handler, RegisterServiceOptions{NewMessage: newTestMessage})

	// Every registered tool should carry an object-typed output schema.
	tools := listTools(t, s)
	g.Expect(tools).ToNot(BeEmpty())
	for _, tool := range tools {
		schema, ok := tool.OutputSchema.(map[string]any)
		g.Expect(ok).To(BeTrue(), "tool %q missing output schema", tool.Name)
		g.Expect(schema["type"]).To(Equal("object"), "tool %q output schema must be a JSON object", tool.Name)
	}

	// The handler's result populates StructuredContent with the same JSON
	// payload as the text content.
	res := mcptest.Call(t, s, "testdata_TestService_GetItem", map[string]any{"id": "abc"})
	g.Expect(res.IsError).To(BeFalse())
	g.Expect(res.StructuredContent).To(HaveKey("item"))
	var fromText map[string]any
	g.Expect(json.Unmarshal([]byte(mcptest.Text(t, res)), &fromText)).To(Succeed())
	g.Expect(fromText).To(Equal(res.StructuredContent))
}

func TestRegisterService_Standard(t *testing.T) {
	g := NewWithT(t)

	called := map[string]bool{}
	handler := func(ctx context.Context, method protoreflect.MethodDescriptor, req proto.Message) (proto.Message, error) {
		called[string(method.Name())] = true
		if string(method.Name()) == "GetItem" {
			return &testdata.GetItemResponse{
				Item: &testdata.Item{Id: req.(*testdata.GetItemRequest).Id, Name: "Found Item"},
			}, nil
		}
		return newTestMessage(method.Output()), nil
	}
	s := connectService(t, testServiceDescriptor(), handler, RegisterServiceOptions{NewMessage: newTestMessage})

	res := mcptest.Call(t, s, "testdata_TestService_GetItem", map[string]any{"id": "test-123"})
	g.Expect(res.IsError).To(BeFalse())
	g.Expect(called["GetItem"]).To(BeTrue())
	g.Expect(mcptest.Text(t, res)).To(ContainSubstring("Found Item"))
}

func TestRegisterService_WithExtraProperties(t *testing.T) {
	g := NewWithT(t)

	type apiKeyCtx struct{}
	var capturedAPIKey any
	handler := func(ctx context.Context, method protoreflect.MethodDescriptor, req proto.Message) (proto.Message, error) {
		capturedAPIKey = ctx.Value(apiKeyCtx{})
		return newTestMessage(method.Output()), nil
	}
	s := connectService(t, testServiceDescriptor(), handler, RegisterServiceOptions{
		NewMessage: newTestMessage,
		ExtraProperties: []runtime.ExtraProperty{
			{Name: "api_key", Description: "API key", Required: true, ContextKey: apiKeyCtx{}},
		},
	})

	res := mcptest.Call(t, s, "testdata_TestService_GetItem", map[string]any{"id": "test-1", "api_key": "sk-secret"})
	g.Expect(res.IsError).To(BeFalse())
	g.Expect(capturedAPIKey).To(Equal("sk-secret"))
}

func TestRegisterService_ToolList(t *testing.T) {
	g := NewWithT(t)

	handler := func(ctx context.Context, method protoreflect.MethodDescriptor, req proto.Message) (proto.Message, error) {
		return newTestMessage(method.Output()), nil
	}
	s := connectService(t, testServiceDescriptor(), handler, RegisterServiceOptions{
		NewMessage: newTestMessage,
		CommentProvider: func(method protoreflect.MethodDescriptor) string {
			return "Description for " + string(method.Name())
		},
	})

	tools := listTools(t, s)
	g.Expect(tools).To(HaveLen(4)) // TestService has 4 unary RPCs

	names := make([]string, 0, len(tools))
	for _, tool := range tools {
		names = append(names, tool.Name)
		g.Expect(tool.Description).To(HavePrefix("Description for "))
	}
	g.Expect(names).To(ConsistOf(
		"testdata_TestService_CreateItem",
		"testdata_TestService_GetItem",
		"testdata_TestService_ProcessWellKnownTypes",
		"testdata_TestService_TestValidation",
	))
}

func TestRegisterService_ZeroConfigDynamicPB(t *testing.T) {
	g := NewWithT(t)

	var calledMethod string
	handler := func(ctx context.Context, method protoreflect.MethodDescriptor, req proto.Message) (proto.Message, error) {
		calledMethod = string(method.Name())
		// With dynamicpb, req is a *dynamicpb.Message, not a concrete type.
		idField := req.ProtoReflect().Descriptor().Fields().ByName("id")
		g.Expect(idField).ToNot(BeNil())
		g.Expect(req.ProtoReflect().Get(idField).String()).To(Equal("dynamic-456"))
		return DynamicNewMessage(method.Output()), nil
	}
	// NewMessage intentionally omitted: defaults to dynamicpb.
	s := connectService(t, testServiceDescriptor(), handler, RegisterServiceOptions{})

	res := mcptest.Call(t, s, "testdata_TestService_GetItem", map[string]any{"id": "dynamic-456"})
	g.Expect(res.IsError).To(BeFalse())
	g.Expect(calledMethod).To(Equal("GetItem"))
}

// go-sdk's low-level AddTool panics on a missing or non-object schema, so
// registering every unary method of the edge-case and test services proves the
// dynamic path never produces one.
func TestRegisterService_AllEdgeCaseToolsRegister(t *testing.T) {
	g := NewWithT(t)

	handler := func(ctx context.Context, method protoreflect.MethodDescriptor, req proto.Message) (proto.Message, error) {
		return DynamicNewMessage(method.Output()), nil
	}
	for _, name := range []protoreflect.FullName{"testdata.TestService", "testdata.EdgeCaseService", "testdata.ToolNamingService"} {
		d, err := protoregistry.GlobalFiles.FindDescriptorByName(name)
		g.Expect(err).ToNot(HaveOccurred())
		sd := d.(protoreflect.ServiceDescriptor)

		unary := 0
		for i := 0; i < sd.Methods().Len(); i++ {
			if m := sd.Methods().Get(i); !m.IsStreamingClient() && !m.IsStreamingServer() {
				unary++
			}
		}
		s := connectService(t, sd, handler, RegisterServiceOptions{})
		tools := listTools(t, s)
		g.Expect(tools).To(HaveLen(unary), string(name))
		for _, tool := range tools {
			g.Expect(tool.InputSchema).ToNot(BeNil(), tool.Name)
			g.Expect(tool.OutputSchema).ToNot(BeNil(), tool.Name)
		}
	}
}

func TestDynamicNewMessage(t *testing.T) {
	g := NewWithT(t)
	md := (&testdata.GetItemRequest{}).ProtoReflect().Descriptor()
	msg := DynamicNewMessage(md)
	g.Expect(msg).ToNot(BeNil())
	g.Expect(string(msg.ProtoReflect().Descriptor().FullName())).To(Equal("testdata.GetItemRequest"))
}
