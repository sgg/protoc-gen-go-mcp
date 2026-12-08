package gen

import (
	"fmt"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/descriptorpb"

	pggmcp "github.com/sgg/protoc-gen-go-mcp/pkg/pggmcp/v1alpha1"
)

// ToolAnnotationsForMethod returns the MCP tool annotations configured by
// the (pggmcp.v1alpha1.tool_annotations) option, or nil when the option is
// absent or sets no hint. Unset hints stay at the MCP defaults: they are
// not emitted, which matters for destructiveHint (default true).
//
// Setting read_only_hint and destructive_hint both to true is an error:
// destructiveHint is only meaningful for tools that are not read-only.
func ToolAnnotationsForMethod(method protoreflect.MethodDescriptor) (*mcp.ToolAnnotations, error) {
	opts, ok := method.Options().(*descriptorpb.MethodOptions)
	if !ok || opts == nil || !proto.HasExtension(opts, pggmcp.E_ToolAnnotations) {
		return nil, nil
	}
	a, _ := proto.GetExtension(opts, pggmcp.E_ToolAnnotations).(*pggmcp.ToolAnnotations)
	if a == nil {
		return nil, nil
	}
	if a.GetReadOnlyHint() && a.GetDestructiveHint() {
		return nil, fmt.Errorf("%s: (pggmcp.v1alpha1.tool_annotations): read_only_hint and destructive_hint cannot both be true", method.FullName())
	}
	if a.ReadOnlyHint == nil && a.DestructiveHint == nil && a.IdempotentHint == nil && a.GetTitle() == "" {
		return nil, nil
	}
	out := &mcp.ToolAnnotations{
		ReadOnlyHint:   a.GetReadOnlyHint(),
		IdempotentHint: a.GetIdempotentHint(),
		Title:          a.GetTitle(),
	}
	if a.DestructiveHint != nil {
		out.DestructiveHint = proto.Bool(a.GetDestructiveHint())
	}
	return out, nil
}
