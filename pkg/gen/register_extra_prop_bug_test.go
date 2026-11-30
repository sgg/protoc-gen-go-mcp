package gen

import (
	"context"
	"testing"

	. "github.com/onsi/gomega"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"

	"github.com/sgg/protoc-gen-go-mcp/internal/mcptest"
	"github.com/sgg/protoc-gen-go-mcp/pkg/runtime"
	testdata "github.com/sgg/protoc-gen-go-mcp/pkg/testdata/gen/go/testdata"
)

// An extra property whose name collides with a real proto field must be moved
// into the context and removed from the arguments, not leak into the request.
func TestExtraPropBug_NameCollisionWithProtoField(t *testing.T) {
	g := NewWithT(t)

	type idOverrideKey struct{}
	var capturedContextVal any
	var capturedProtoID string
	handler := func(ctx context.Context, method protoreflect.MethodDescriptor, req proto.Message) (proto.Message, error) {
		capturedContextVal = ctx.Value(idOverrideKey{})
		if getReq, ok := req.(*testdata.GetItemRequest); ok {
			capturedProtoID = getReq.Id
		}
		return newTestMessage(method.Output()), nil
	}
	s := connectService(t, testServiceDescriptor(), handler, RegisterServiceOptions{
		NewMessage: newTestMessage,
		ExtraProperties: []runtime.ExtraProperty{
			// Same name as the "id" field on GetItemRequest.
			{Name: "id", Description: "Override ID for routing", Required: true, ContextKey: idOverrideKey{}},
		},
	})

	res := mcptest.Call(t, s, "testdata_TestService_GetItem", map[string]any{"id": "route-to-shard-7"})
	g.Expect(res.IsError).To(BeFalse())
	g.Expect(capturedContextVal).To(Equal("route-to-shard-7"))
	g.Expect(capturedProtoID).To(Equal(""),
		"extra property 'id' must not leak into GetItemRequest.Id, got %q", capturedProtoID)
}

// An extra property named like a proto field of an incompatible type
// ("tags" is repeated string; the extra property is a string) must be stripped
// before unmarshaling so the handler still runs.
func TestExtraPropBug_ExtraPropsNotStrippedBeforeUnmarshal(t *testing.T) {
	g := NewWithT(t)

	type tenantKey struct{}
	var capturedTenant any
	var handlerCalled bool
	handler := func(ctx context.Context, method protoreflect.MethodDescriptor, req proto.Message) (proto.Message, error) {
		handlerCalled = true
		capturedTenant = ctx.Value(tenantKey{})
		return newTestMessage(method.Output()), nil
	}
	s := connectService(t, testServiceDescriptor(), handler, RegisterServiceOptions{
		NewMessage: newTestMessage,
		ExtraProperties: []runtime.ExtraProperty{
			{Name: "tags", Description: "Tenant identifier", Required: true, ContextKey: tenantKey{}},
		},
	})

	res := mcptest.Call(t, s, "testdata_TestService_CreateItem", map[string]any{"name": "Widget", "tags": "tenant-42"})
	g.Expect(res.IsError).To(BeFalse())
	g.Expect(handlerCalled).To(BeTrue(), "extra property 'tags' collided with proto field 'tags' and broke unmarshaling")
	g.Expect(capturedTenant).To(Equal("tenant-42"))
}
