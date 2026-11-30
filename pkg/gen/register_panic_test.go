package gen

import (
	"context"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	. "github.com/onsi/gomega"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"

	"github.com/sgg/protoc-gen-go-mcp/internal/mcptest"
	"github.com/sgg/protoc-gen-go-mcp/pkg/runtime"
)

// A NewMessage that returns nil (a partial implementation that does not know a
// message type) must produce an error for the caller, never a server panic.
func TestRegister_PanicOnNilNewMessage(t *testing.T) {
	g := NewWithT(t)

	handler := func(ctx context.Context, method protoreflect.MethodDescriptor, req proto.Message) (proto.Message, error) {
		return newTestMessage(method.Output()), nil
	}
	nilNewMessage := func(protoreflect.MessageDescriptor) proto.Message { return nil }
	s := connectService(t, testServiceDescriptor(), handler, RegisterServiceOptions{NewMessage: nilNewMessage})

	res, err := s.CallTool(context.Background(), &mcp.CallToolParams{
		Name:      "testdata_TestService_GetItem",
		Arguments: map[string]any{"id": "test-123"},
	})
	g.Expect(err != nil || res.IsError).To(BeTrue(), "nil NewMessage must surface as an error")
}

// Arguments that are not a JSON object must not reach the handler and must be
// reported to the model as an error result.
func TestRegister_PanicOnNilArguments_WithExtraProperties(t *testing.T) {
	g := NewWithT(t)

	type apiKeyCtx struct{}
	handlerCalled := false
	handler := func(ctx context.Context, method protoreflect.MethodDescriptor, req proto.Message) (proto.Message, error) {
		handlerCalled = true
		return newTestMessage(method.Output()), nil
	}
	s := connectService(t, testServiceDescriptor(), handler, RegisterServiceOptions{
		NewMessage: newTestMessage,
		ExtraProperties: []runtime.ExtraProperty{
			{Name: "api_key", Description: "API key", Required: true, ContextKey: apiKeyCtx{}},
		},
	})

	res := mcptest.Call(t, s, "testdata_TestService_GetItem", "not-a-map")
	g.Expect(handlerCalled).To(BeFalse(), "handler must not be called with non-object arguments")
	g.Expect(res.IsError).To(BeTrue())
	g.Expect(mcptest.Text(t, res)).To(ContainSubstring("JSON object"))
}
