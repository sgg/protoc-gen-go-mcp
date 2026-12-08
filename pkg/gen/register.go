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

package gen

import (
	"context"
	"fmt"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/sgg/protoc-gen-go-mcp/pkg/runtime"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/dynamicpb"
)

// Handler is a function that handles an MCP tool call for a specific RPC method.
// It receives the unmarshaled proto request and returns a proto response.
// This is the interface users implement to handle tool calls dynamically.
type Handler func(ctx context.Context, method protoreflect.MethodDescriptor, req proto.Message) (proto.Message, error)

// NewMessage creates a new empty proto message for the given descriptor.
// Users must provide this because protoreflect descriptors alone can't instantiate messages.
type NewMessage func(descriptor protoreflect.MessageDescriptor) proto.Message

// DynamicNewMessage creates proto messages using dynamicpb. This is the default
// NewMessage implementation when none is provided. It works with any descriptor
// but the resulting messages are dynamic (not concrete Go types).
func DynamicNewMessage(md protoreflect.MessageDescriptor) proto.Message {
	return dynamicpb.NewMessage(md)
}

// RegisterServiceOptions controls how a service is registered as MCP tools.
type RegisterServiceOptions struct {
	// NamePrefix prepends prefix + "_" to every tool name. The result must
	// still be a valid MCP tool name (see ValidateToolName), or
	// RegisterService returns an error.
	NamePrefix string

	// ExtraProperties adds additional properties to all tool schemas.
	ExtraProperties []runtime.ExtraProperty

	// ToolFilter, when non-nil, is consulted with the final tool name
	// (after NamePrefix is applied) and only tools for which it returns
	// true are registered.
	ToolFilter func(toolName string) bool

	// NewMessage creates new proto message instances from descriptors.
	// If nil, defaults to DynamicNewMessage (uses dynamicpb).
	NewMessage NewMessage

	// CommentProvider optionally returns the leading comment for an RPC method.
	// If nil, the method's leading comment from the descriptor's SourceCodeInfo
	// is used (empty for descriptors without it, e.g. those protoc-gen-go embeds).
	CommentProvider func(method protoreflect.MethodDescriptor) string

	// Naming selects how tool names are derived for methods without a
	// (pggmcp.v1alpha1.tool_name) option. The zero value is ToolNamingFullyQualified.
	// Duplicates are only detected within this service: go-sdk's AddTool
	// silently replaces a tool registered twice, so services registered on
	// the same server must not produce the same name.
	Naming ToolNaming
}

// RegisterService dynamically registers all unary RPCs from a protobuf service
// descriptor as MCP tools. This is the reflection-based alternative to the
// static code generation approach.
//
// Unlike the generated code, this works at runtime with any service descriptor,
// making it suitable for proxy/gateway scenarios where you don't have the
// generated types at compile time.
//
// It validates the whole service first and returns an error, registering
// nothing, if any method cannot be exposed as a tool: unsupported types, an
// invalid (pggmcp.v1alpha1.tool_name), or two methods resolving to the same name.
func RegisterService(s *mcp.Server, sd protoreflect.ServiceDescriptor, handler Handler, opts RegisterServiceOptions) error {
	if opts.NewMessage == nil {
		opts.NewMessage = DynamicNewMessage
	}
	schemaOpts := SchemaOptions{}
	cfg := &runtime.Config{ExtraProperties: opts.ExtraProperties}

	// Resolve every name before registering anything so a duplicate leaves
	// the server untouched. Filtered-out tools still count, so the outcome
	// does not depend on the filter.
	type toolMethod struct {
		method protoreflect.MethodDescriptor
		name   string
	}
	var methods []toolMethod
	names := map[string]protoreflect.FullName{}
	for i := range sd.Methods().Len() {
		method := sd.Methods().Get(i)
		// Skip streaming methods
		if method.IsStreamingClient() || method.IsStreamingServer() {
			continue
		}
		if err := ValidateMethodTypes(method); err != nil {
			return err
		}
		name, err := ToolNameForMethod(method, opts.Naming)
		if err != nil {
			return err
		}
		if opts.NamePrefix != "" {
			name = opts.NamePrefix + "_" + name
			if err := ValidateToolName(name); err != nil {
				return fmt.Errorf("%s: with NamePrefix %q: %w", method.FullName(), opts.NamePrefix, err)
			}
		}
		if prev, dup := names[name]; dup {
			return fmt.Errorf("duplicate tool name %q in service %s: claimed by both %s and %s", name, sd.FullName(), prev, method.FullName())
		}
		names[name] = method.FullName()
		methods = append(methods, toolMethod{method, name})
	}

	for _, tm := range methods {
		method := tm.method
		comment := descriptorComment(method)
		if opts.CommentProvider != nil {
			comment = opts.CommentProvider(method)
		}

		annotations, err := ToolAnnotationsForMethod(method)
		if err != nil {
			return err
		}
		tool := runtime.Tool{
			Name:            tm.name,
			Description:     CleanComment(comment),
			RawInputSchema:  marshalTopLevelSchema(method.Input(), schemaOpts),
			RawOutputSchema: marshalTopLevelSchema(method.Output(), outputSchemaOptions(schemaOpts)),
			Annotations:     annotations,
		}

		// tm.name already carries NamePrefix.
		if opts.ToolFilter != nil && !opts.ToolFilter(tool.Name) {
			continue
		}
		if len(opts.ExtraProperties) > 0 {
			tool = runtime.AddExtraPropertiesToTool(tool, opts.ExtraProperties)
		}

		// Capture loop variable
		md := method
		newMsg := opts.NewMessage

		s.AddTool(tool.MCP(), runtime.HandleMessage(cfg, md.Input(),
			func() proto.Message { return newMsg(md.Input()) },
			func(ctx context.Context, req proto.Message) (proto.Message, error) {
				return handler(ctx, md, req)
			},
		))
	}
	return nil
}
