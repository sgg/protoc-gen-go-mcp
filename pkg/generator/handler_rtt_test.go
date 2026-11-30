// Copyright 2025 Redpanda Data, Inc.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//	http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

// Handler-level round-trip tests: a model-shaped tools/call (discriminated oneof
// wrapper, OpenAI-strict null siblings, malformed oneof) goes through the actual
// generated/registered handler -> DecodeArguments -> protojson -> handler ->
// EncodeMessage -> tool result, on the go-sdk server for both generated code and the
// dynamic RegisterService path (dynamicpb). This is the full schema->read->proto
// round trip without a live model.
package generator

import (
	"context"
	"encoding/json"
	"testing"

	. "github.com/onsi/gomega"
	"github.com/sgg/protoc-gen-go-mcp/pkg/gen"
	testdata "github.com/sgg/protoc-gen-go-mcp/pkg/testdata/gen/go/testdata"
	testdatamcp "github.com/sgg/protoc-gen-go-mcp/pkg/testdata/gen/go/testdata/testdatamcp"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/sgg/protoc-gen-go-mcp/internal/mcptest"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
)

func TestRTT_GoSDK_OneofWrapper(t *testing.T) {
	g := NewWithT(t)
	srv := &fullTestServer{}
	s := mcptest.Connect(t, func(m *mcp.Server) {
		testdatamcp.RegisterTestServiceHandler(m, srv)
	})

	t.Run("happy discriminated wrapper", func(t *testing.T) {
		res := mcptest.Call(t, s, "testdata_TestService_CreateItem", map[string]any{
			"name":      "Widget",
			"item_type": map[string]any{"which": "product", "product": map[string]any{"price": 9.99, "quantity": 5}},
		})
		g.Expect(res.IsError).To(BeFalse())
		g.Expect(srv.lastCreateReq.GetProduct()).ToNot(BeNil())
		g.Expect(srv.lastCreateReq.GetProduct().GetPrice()).To(Equal(9.99))
		g.Expect(srv.lastCreateReq.GetProduct().GetQuantity()).To(Equal(int32(5)))
	})

	t.Run("strict shape with null siblings", func(t *testing.T) {
		// Strict clients send every member; unused ones null.
		res := mcptest.Call(t, s, "testdata_TestService_CreateItem", map[string]any{
			"name":        "W2",
			"description": nil,
			"item_type":   map[string]any{"which": "service", "product": nil, "service": map[string]any{"duration": "1h", "recurring": true}},
		})
		g.Expect(res.IsError).To(BeFalse())
		g.Expect(srv.lastCreateReq.GetService()).ToNot(BeNil())
		g.Expect(srv.lastCreateReq.GetService().GetDuration()).To(Equal("1h"))
	})

	t.Run("malformed oneof returns IsError result, not transport error", func(t *testing.T) {
		res := mcptest.Call(t, s, "testdata_TestService_CreateItem", map[string]any{
			"name":      "bad",
			"item_type": map[string]any{"which": "product", "product": nil, "service": map[string]any{"duration": "1h"}},
		})
		g.Expect(res.IsError).To(BeTrue())
		// The message must name the fix so the model can self-correct.
		g.Expect(mcptest.Text(t, res)).To(ContainSubstring("product"))
	})
}

// TestRTT_DynamicPath drives gen.RegisterService (dynamicpb) end to end: an input
// oneof wrapper decodes onto a dynamic message, and a response whose oneof is a
// false bool is re-wrapped (which first) in the structured result.
func TestRTT_DynamicPath(t *testing.T) {
	g := NewWithT(t)
	sd := (&testdata.OneofRecursiveRequest{}).ProtoReflect().Descriptor().
		ParentFile().Services().ByName("EdgeCaseService")
	g.Expect(sd).ToNot(BeNil())

	var gotReq proto.Message
	handler := func(_ context.Context, m protoreflect.MethodDescriptor, req proto.Message) (proto.Message, error) {
		gotReq = req
		// Respond with a false-bool oneof member; encode must use WhichOneof, not
		// JSON scanning, to know it is set.
		return &testdata.OneofRecursiveResponse{
			Result: &testdata.OneofRecursiveResponse_Ok{Ok: false},
		}, nil
	}

	s := mcptest.Connect(t, func(m *mcp.Server) {
		g.Expect(gen.RegisterService(m, sd, handler, gen.RegisterServiceOptions{})).To(Succeed())
	})

	t.Run("input oneof decodes onto dynamicpb", func(t *testing.T) {
		res := mcptest.Call(t, s, "testdata_EdgeCaseService_OneofRecursive", map[string]any{
			"node": map[string]any{"which": "leaf", "leaf": "hello"},
		})
		g.Expect(res.IsError).To(BeFalse())
		// The request the handler saw must have the leaf oneof member set.
		nodeOneof := gotReq.ProtoReflect().Descriptor().Oneofs().ByName("node")
		set := gotReq.ProtoReflect().WhichOneof(nodeOneof)
		g.Expect(set).ToNot(BeNil())
		g.Expect(string(set.Name())).To(Equal("leaf"))
	})

	t.Run("response false-bool oneof re-wrapped which-first", func(t *testing.T) {
		res := mcptest.Call(t, s, "testdata_EdgeCaseService_OneofRecursive", map[string]any{
			"node": map[string]any{"which": "leaf", "leaf": "x"},
		})
		text := mcptest.Text(t, res)
		// "which" must serialize before the value (ordering is a real invariant).
		g.Expect(text).To(ContainSubstring(`"result":{"which":"ok"`))
		var encoded map[string]any
		g.Expect(json.Unmarshal([]byte(text), &encoded)).To(Succeed())
		resultOneof, ok := encoded["result"].(map[string]any)
		g.Expect(ok).To(BeTrue(), "result oneof should be a discriminated object: %s", text)
		g.Expect(resultOneof["which"]).To(Equal("ok"))
		// false-bool member is found via WhichOneof, not JSON scanning.
		g.Expect(resultOneof["ok"]).To(Equal(false))
	})

	t.Run("malformed oneof -> IsError", func(t *testing.T) {
		res := mcptest.Call(t, s, "testdata_EdgeCaseService_OneofRecursive", map[string]any{
			"node": map[string]any{"which": "tree"}, // no value supplied
		})
		g.Expect(res.IsError).To(BeTrue())
	})
}
