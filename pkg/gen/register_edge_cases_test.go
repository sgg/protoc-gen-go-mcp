package gen

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	. "github.com/onsi/gomega"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"

	"github.com/sgg/protoc-gen-go-mcp/internal/mcptest"
	"github.com/sgg/protoc-gen-go-mcp/pkg/runtime"
	testdata "github.com/sgg/protoc-gen-go-mcp/pkg/testdata/gen/go/testdata"
)

func echoOutput(_ context.Context, method protoreflect.MethodDescriptor, _ proto.Message) (proto.Message, error) {
	return newTestMessage(method.Output()), nil
}

func TestRegisterService_HandlerReturnsError(t *testing.T) {
	g := NewWithT(t)
	handler := func(context.Context, protoreflect.MethodDescriptor, proto.Message) (proto.Message, error) {
		return nil, errors.New("handler exploded")
	}
	s := connectService(t, testServiceDescriptor(), handler, RegisterServiceOptions{NewMessage: newTestMessage})

	// The error is a tool result, not a protocol error (mcptest.Call fails on the latter).
	res := mcptest.Call(t, s, "testdata_TestService_GetItem", map[string]any{"id": "test-1"})
	g.Expect(res.IsError).To(BeTrue())
	g.Expect(mcptest.Text(t, res)).To(ContainSubstring("handler exploded"))
}

func TestRegisterService_CommentProvider(t *testing.T) {
	g := NewWithT(t)
	comments := map[string]string{
		"CreateItem":            "Create a new item in the store",
		"GetItem":               "Retrieve an item by its identifier",
		"ProcessWellKnownTypes": "Process messages with well-known types",
		"TestValidation":        "Validate input with protovalidate",
	}
	s := connectService(t, testServiceDescriptor(), echoOutput, RegisterServiceOptions{
		NewMessage: newTestMessage,
		CommentProvider: func(method protoreflect.MethodDescriptor) string {
			return comments[string(method.Name())]
		},
	})

	found := map[string]string{}
	for _, tool := range listTools(t, s) {
		found[tool.Name] = tool.Description
	}
	g.Expect(found).To(HaveKeyWithValue("testdata_TestService_CreateItem", "Create a new item in the store"))
	g.Expect(found).To(HaveKeyWithValue("testdata_TestService_GetItem", "Retrieve an item by its identifier"))
}

func TestRegisterService_NilCommentProvider(t *testing.T) {
	g := NewWithT(t)
	// CommentProvider is nil: descriptions are empty.
	s := connectService(t, testServiceDescriptor(), echoOutput, RegisterServiceOptions{NewMessage: newTestMessage})
	tools := listTools(t, s)
	g.Expect(tools).ToNot(BeEmpty())
	for _, tool := range tools {
		g.Expect(tool.Description).To(BeEmpty())
	}
}

func TestRegisterService_ExtraPropertyNotInArgs(t *testing.T) {
	g := NewWithT(t)
	type tokenKey struct{}
	var capturedToken any
	handler := func(ctx context.Context, method protoreflect.MethodDescriptor, _ proto.Message) (proto.Message, error) {
		capturedToken = ctx.Value(tokenKey{})
		return newTestMessage(method.Output()), nil
	}
	s := connectService(t, testServiceDescriptor(), handler, RegisterServiceOptions{
		NewMessage: newTestMessage,
		ExtraProperties: []runtime.ExtraProperty{
			{Name: "auth_token", Description: "Auth token", Required: false, ContextKey: tokenKey{}},
		},
	})

	res := mcptest.Call(t, s, "testdata_TestService_GetItem", map[string]any{"id": "test-1"})
	g.Expect(res.IsError).To(BeFalse())
	g.Expect(capturedToken).To(BeNil()) // not provided
}

func TestRegisterService_EdgeCaseService_AllMethods(t *testing.T) {
	g := NewWithT(t)
	file := (&testdata.DeepNestingRequest{}).ProtoReflect().Descriptor().ParentFile()
	sd := file.Services().ByName("EdgeCaseService")
	g.Expect(sd).ToNot(BeNil())

	handler := func(_ context.Context, method protoreflect.MethodDescriptor, _ proto.Message) (proto.Message, error) {
		return DynamicNewMessage(method.Output()), nil
	}
	s := connectService(t, sd, handler, RegisterServiceOptions{})

	names := []string{}
	for _, tool := range listTools(t, s) {
		names = append(names, tool.Name)
	}
	// EdgeCaseService has 9 unary RPCs.
	g.Expect(names).To(ConsistOf(
		"testdata_EdgeCaseService_DeepNesting",
		"testdata_EdgeCaseService_AllScalarTypes",
		"testdata_EdgeCaseService_RepeatedMessages",
		"testdata_EdgeCaseService_MapVariants",
		"testdata_EdgeCaseService_EnumFields",
		"testdata_EdgeCaseService_MultipleOneofs",
		"testdata_EdgeCaseService_NumericValidation",
		"testdata_EdgeCaseService_RecursiveTree",
		"testdata_EdgeCaseService_OneofRecursive",
	))
}

func TestRegisterService_DiscardUnknownFields(t *testing.T) {
	g := NewWithT(t)
	var handlerCalled bool
	handler := func(ctx context.Context, method protoreflect.MethodDescriptor, req proto.Message) (proto.Message, error) {
		handlerCalled = true
		return newTestMessage(method.Output()), nil
	}
	s := connectService(t, testServiceDescriptor(), handler, RegisterServiceOptions{NewMessage: newTestMessage})

	res := mcptest.Call(t, s, "testdata_TestService_GetItem", map[string]any{"id": "test-1", "unknown_field": "should be ignored"})
	g.Expect(res.IsError).To(BeFalse())
	g.Expect(handlerCalled).To(BeTrue())
}

func TestRegisterService_MultipleExtraProperties(t *testing.T) {
	g := NewWithT(t)
	type tokenKey struct{}
	type regionKey struct{}
	var capturedToken, capturedRegion any
	handler := func(ctx context.Context, method protoreflect.MethodDescriptor, req proto.Message) (proto.Message, error) {
		capturedToken = ctx.Value(tokenKey{})
		capturedRegion = ctx.Value(regionKey{})
		return newTestMessage(method.Output()), nil
	}
	s := connectService(t, testServiceDescriptor(), handler, RegisterServiceOptions{
		NewMessage: newTestMessage,
		ExtraProperties: []runtime.ExtraProperty{
			{Name: "auth_token", Description: "Auth token", Required: true, ContextKey: tokenKey{}},
			{Name: "region", Description: "AWS region", Required: false, ContextKey: regionKey{}},
		},
	})

	mcptest.Call(t, s, "testdata_TestService_GetItem", map[string]any{"id": "test-1", "auth_token": "sk-123", "region": "us-east-1"})
	g.Expect(capturedToken).To(Equal("sk-123"))
	g.Expect(capturedRegion).To(Equal("us-east-1"))
}

func TestRegisterService_ToolCallReturnsResponse(t *testing.T) {
	g := NewWithT(t)
	handler := func(ctx context.Context, method protoreflect.MethodDescriptor, req proto.Message) (proto.Message, error) {
		if string(method.Name()) == "GetItem" {
			return &testdata.GetItemResponse{Item: &testdata.Item{Id: req.(*testdata.GetItemRequest).Id, Name: "Widget"}}, nil
		}
		return newTestMessage(method.Output()), nil
	}
	s := connectService(t, testServiceDescriptor(), handler, RegisterServiceOptions{NewMessage: newTestMessage})

	res := mcptest.Call(t, s, "testdata_TestService_GetItem", map[string]any{"id": "item-42"})
	g.Expect(res.Content).To(HaveLen(1))
	var itemResp map[string]any
	g.Expect(json.Unmarshal([]byte(mcptest.Text(t, res)), &itemResp)).To(Succeed())
	item := itemResp["item"].(map[string]any)
	g.Expect(item["id"]).To(Equal("item-42"))
	g.Expect(item["name"]).To(Equal("Widget"))
}

func TestToolForMethod_EdgeCaseService(t *testing.T) {
	g := NewWithT(t)
	file := (&testdata.DeepNestingRequest{}).ProtoReflect().Descriptor().ParentFile()
	svc := file.Services().ByName("EdgeCaseService")
	g.Expect(svc).ToNot(BeNil())

	for i := 0; i < svc.Methods().Len(); i++ {
		method := svc.Methods().Get(i)
		t.Run(string(method.Name()), func(t *testing.T) {
			g := NewWithT(t)
			tool, err := ToolForMethod(method, "Test "+string(method.Name()), ToolNamingFullyQualified)
			if err != nil {
				t.Fatal(err)
			}
			g.Expect(len(tool.Name)).To(BeNumerically("<=", MaxToolNameLength))
			g.Expect(tool.Description).To(HavePrefix("Test "))
			// Input and output schemas are valid JSON with a plain object root
			// and carry no top-level union keyword.
			for _, raw := range []json.RawMessage{tool.RawInputSchema, tool.RawOutputSchema} {
				var schema map[string]any
				g.Expect(json.Unmarshal(raw, &schema)).To(Succeed())
				g.Expect(schema["type"]).To(Equal("object"))
				g.Expect(schema).ToNot(HaveKey("anyOf"))
				g.Expect(schema).ToNot(HaveKey("oneOf"))
				g.Expect(schema).ToNot(HaveKey("allOf"))
			}
		})
	}
}

func TestRegisterService_EmptyArguments(t *testing.T) {
	g := NewWithT(t)
	var capturedReq *testdata.GetItemRequest
	handler := func(ctx context.Context, method protoreflect.MethodDescriptor, req proto.Message) (proto.Message, error) {
		if string(method.Name()) == "GetItem" {
			capturedReq = req.(*testdata.GetItemRequest)
		}
		return newTestMessage(method.Output()), nil
	}
	s := connectService(t, testServiceDescriptor(), handler, RegisterServiceOptions{NewMessage: newTestMessage})

	mcptest.Call(t, s, "testdata_TestService_GetItem", map[string]any{})
	g.Expect(capturedReq).ToNot(BeNil())
	g.Expect(capturedReq.Id).To(Equal("")) // zero value
}

func TestRegisterService_ExtraPropertiesInSchema(t *testing.T) {
	g := NewWithT(t)
	s := connectService(t, testServiceDescriptor(), echoOutput, RegisterServiceOptions{
		NewMessage: newTestMessage,
		ExtraProperties: []runtime.ExtraProperty{
			{Name: "session_id", Description: "Session identifier", Required: true, ContextKey: "session"},
		},
	})

	for _, tool := range listTools(t, s) {
		schema := tool.InputSchema.(map[string]any)
		props := schema["properties"].(map[string]any)
		g.Expect(props).To(HaveKey("session_id"), "tool %s missing session_id", tool.Name)
		sessionProp := props["session_id"].(map[string]any)
		g.Expect(sessionProp["type"]).To(Equal("string"))
		g.Expect(sessionProp["description"]).To(Equal("Session identifier"))
		g.Expect(schema["required"]).To(ContainElement("session_id"), "tool %s", tool.Name)
	}
}
