package runtime

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	. "github.com/onsi/gomega"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"

	"github.com/sgg/protoc-gen-go-mcp/internal/mcptest"
	testdata "github.com/sgg/protoc-gen-go-mcp/pkg/testdata/gen/go/testdata"
)

type ctxKey struct{}

// newCreateItemSession registers a CreateItem-shaped tool backed by call and
// returns a connected client plus the request the handler last saw.
func newCreateItemSession(t *testing.T, cfg *Config, call func(context.Context, *testdata.CreateItemRequest) (*testdata.CreateItemResponse, error)) *mcp.ClientSession {
	t.Helper()
	tool := Tool{Name: "create_item", RawInputSchema: json.RawMessage(`{"type":"object"}`), RawOutputSchema: json.RawMessage(`{"type":"object"}`)}
	return mcptest.Connect(t, func(s *mcp.Server) {
		s.AddTool(tool.MCP(), Handle(cfg, call))
	})
}

func TestHandle(t *testing.T) {
	var last *testdata.CreateItemRequest
	var lastCtx context.Context
	ok := func(ctx context.Context, r *testdata.CreateItemRequest) (*testdata.CreateItemResponse, error) {
		last, lastCtx = r, ctx
		return &testdata.CreateItemResponse{Id: "created-1"}, nil
	}

	t.Run("happy path returns structured and text content", func(t *testing.T) {
		g := NewWithT(t)
		s := newCreateItemSession(t, NewConfig(), ok)
		res := mcptest.Call(t, s, "create_item", map[string]any{"name": "Widget", "tags": []string{"sale"}})
		g.Expect(res.IsError).To(BeFalse())
		g.Expect(last.GetName()).To(Equal("Widget"))
		g.Expect(last.GetTags()).To(ConsistOf("sale"))
		g.Expect(res.StructuredContent).To(HaveKeyWithValue("id", "created-1"))
		g.Expect(mcptest.Text(t, res)).To(ContainSubstring("created-1"))
	})

	t.Run("absent arguments decode as an empty message", func(t *testing.T) {
		g := NewWithT(t)
		last = nil
		s := newCreateItemSession(t, NewConfig(), ok)
		res := mcptest.Call(t, s, "create_item", nil)
		g.Expect(res.IsError).To(BeFalse())
		g.Expect(last).ToNot(BeNil())
		g.Expect(last.GetName()).To(BeEmpty())
	})

	t.Run("null arguments decode as an empty message", func(t *testing.T) {
		g := NewWithT(t)
		last = nil
		s := newCreateItemSession(t, NewConfig(), ok)
		res := mcptest.Call(t, s, "create_item", json.RawMessage("null"))
		g.Expect(res.IsError).To(BeFalse())
		g.Expect(last).ToNot(BeNil())
	})

	t.Run("array arguments return an IsError result", func(t *testing.T) {
		g := NewWithT(t)
		s := newCreateItemSession(t, NewConfig(), ok)
		res := mcptest.Call(t, s, "create_item", []string{"x"})
		g.Expect(res.IsError).To(BeTrue())
		g.Expect(mcptest.Text(t, res)).To(ContainSubstring("JSON object"))
	})

	t.Run("type mismatch returns an IsError result not a transport error", func(t *testing.T) {
		g := NewWithT(t)
		s := newCreateItemSession(t, NewConfig(), ok)
		res := mcptest.Call(t, s, "create_item", map[string]any{"name": 5})
		g.Expect(res.IsError).To(BeTrue())
		g.Expect(mcptest.Text(t, res)).To(ContainSubstring("name"))
	})

	t.Run("malformed oneof names the member so the model can self-correct", func(t *testing.T) {
		g := NewWithT(t)
		s := newCreateItemSession(t, NewConfig(), ok)
		res := mcptest.Call(t, s, "create_item", map[string]any{
			"name":      "bad",
			"item_type": map[string]any{"which": "product", "product": nil, "service": map[string]any{"duration": "1h"}},
		})
		g.Expect(res.IsError).To(BeTrue())
		g.Expect(mcptest.Text(t, res)).To(ContainSubstring("product"))
	})

	t.Run("extra property reaches ctx and never the request", func(t *testing.T) {
		g := NewWithT(t)
		last = nil
		cfg := NewConfig()
		// "name" collides with a real request field on purpose: if the
		// value were not removed before decode it would land in last.Name.
		cfg.ExtraProperties = []ExtraProperty{{Name: "name", ContextKey: ctxKey{}}}
		s := newCreateItemSession(t, cfg, ok)
		res := mcptest.Call(t, s, "create_item", map[string]any{"name": "alice"})
		g.Expect(res.IsError).To(BeFalse())
		g.Expect(lastCtx.Value(ctxKey{})).To(Equal("alice"))
		g.Expect(last.GetName()).To(BeEmpty())
	})

	t.Run("handler error becomes an IsError status result", func(t *testing.T) {
		g := NewWithT(t)
		s := newCreateItemSession(t, NewConfig(), func(context.Context, *testdata.CreateItemRequest) (*testdata.CreateItemResponse, error) {
			return nil, status.Error(codes.NotFound, "no such item")
		})
		res := mcptest.Call(t, s, "create_item", map[string]any{"name": "x"})
		g.Expect(res.IsError).To(BeTrue())
		g.Expect(mcptest.Text(t, res)).To(ContainSubstring("NOT_FOUND"))
	})
}

// A dynamic handler that returns (nil, nil) or panics must not take the whole
// server process down: go-sdk runs each request in its own goroutine with no
// recover, so either would kill a stdio server.
func TestHandleMessage_NilResponseAndPanicDoNotCrashServer(t *testing.T) {
	desc := (&testdata.CreateItemRequest{}).ProtoReflect().Descriptor()
	newReq := func() proto.Message { return &testdata.CreateItemRequest{} }
	tool := Tool{Name: "t", RawInputSchema: json.RawMessage(`{"type":"object"}`)}

	connect := func(t *testing.T, call func(context.Context, proto.Message) (proto.Message, error)) *mcp.ClientSession {
		return mcptest.Connect(t, func(s *mcp.Server) {
			s.AddTool(tool.MCP(), HandleMessage(nil, desc, newReq, call))
		})
	}

	t.Run("nil response without error returns an IsError result", func(t *testing.T) {
		g := NewWithT(t)
		s := connect(t, func(context.Context, proto.Message) (proto.Message, error) { return nil, nil })
		res := mcptest.Call(t, s, "t", map[string]any{"name": "x"})
		g.Expect(res.IsError).To(BeTrue())
		g.Expect(mcptest.Text(t, res)).To(ContainSubstring("no response"))
	})

	t.Run("panic in the handler returns an IsError result and the server keeps serving", func(t *testing.T) {
		g := NewWithT(t)
		calls := 0
		s := connect(t, func(context.Context, proto.Message) (proto.Message, error) {
			calls++
			if calls == 1 {
				panic("boom")
			}
			return &testdata.CreateItemResponse{Id: "ok"}, nil
		})
		res := mcptest.Call(t, s, "t", map[string]any{"name": "x"})
		g.Expect(res.IsError).To(BeTrue())
		g.Expect(mcptest.Text(t, res)).To(ContainSubstring("internal error"))

		res2 := mcptest.Call(t, s, "t", map[string]any{"name": "x"})
		g.Expect(res2.IsError).To(BeFalse())
	})
}
