package gen

import (
	"fmt"

	"google.golang.org/protobuf/reflect/protoreflect"
)

// nonObjectWellKnown lists the well-known types protojson encodes as something
// other than a JSON object (a string, number, bool or array). MCP tool
// arguments and structured output must be objects, so none of these can be a
// method's request or response message. Empty, Struct and Any encode as
// objects and are fine.
var nonObjectWellKnown = map[protoreflect.FullName]bool{
	"google.protobuf.Timestamp":   true,
	"google.protobuf.Duration":    true,
	"google.protobuf.FieldMask":   true,
	"google.protobuf.Value":       true,
	"google.protobuf.ListValue":   true,
	"google.protobuf.DoubleValue": true,
	"google.protobuf.FloatValue":  true,
	"google.protobuf.Int32Value":  true,
	"google.protobuf.UInt32Value": true,
	"google.protobuf.Int64Value":  true,
	"google.protobuf.UInt64Value": true,
	"google.protobuf.StringValue": true,
	"google.protobuf.BoolValue":   true,
	"google.protobuf.BytesValue":  true,
}

// ValidateMethodTypes reports an error when method's request or response is a
// well-known type with no JSON object form, since the tool could never be
// called or answered correctly. Use a message with a field of that type
// instead.
func ValidateMethodTypes(method protoreflect.MethodDescriptor) error {
	for _, side := range []struct {
		role string
		md   protoreflect.MessageDescriptor
	}{{"request", method.Input()}, {"response", method.Output()}} {
		if nonObjectWellKnown[side.md.FullName()] {
			return fmt.Errorf("%s: %s type %s is not a JSON object when encoded and cannot be a tool input or output; wrap it in a message", method.FullName(), side.role, side.md.FullName())
		}
	}
	return nil
}
