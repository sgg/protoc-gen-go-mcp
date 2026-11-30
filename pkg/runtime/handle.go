package runtime

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
)

// Handle returns a go-sdk tool handler that decodes the call arguments into a
// fresh Q, invokes call, and encodes the response. Q must be a generated
// message pointer type (it is instantiated through protobuf reflection).
func Handle[Q, R proto.Message](cfg *Config, call func(context.Context, Q) (R, error)) mcp.ToolHandler {
	var zero Q
	return HandleMessage(cfg, zero.ProtoReflect().Descriptor(),
		func() proto.Message { return zero.ProtoReflect().New().Interface() },
		func(ctx context.Context, m proto.Message) (proto.Message, error) {
			resp, err := call(ctx, m.(Q))
			return resp, err
		})
}

// HandleMessage is the descriptor-based form of Handle, used by the dynamic
// registration path. in describes the request message and newReq creates an
// empty one per call.
//
// Per call it: parses the arguments (absent, empty or null mean an empty
// object); moves extra-property values into the context and removes them
// from the arguments; rewrites oneof wrappers via DecodeArguments; unmarshals
// into the request; calls call; and encodes the response. Problems with the
// arguments become IsError results so the model can correct itself, as do
// errors returned by call (see StatusResult).
func HandleMessage(cfg *Config, in protoreflect.MessageDescriptor, newReq func() proto.Message, call func(context.Context, proto.Message) (proto.Message, error)) mcp.ToolHandler {
	if cfg == nil {
		cfg = NewConfig()
	}
	return func(ctx context.Context, req *mcp.CallToolRequest) (result *mcp.CallToolResult, err error) {
		// go-sdk serves each request on its own goroutine and does not recover,
		// so a panic in a handler would end the whole server process.
		defer func() {
			if r := recover(); r != nil {
				result, err = ErrorResult("internal error: handler panicked"), nil
			}
		}()

		var raw json.RawMessage
		if req != nil && req.Params != nil {
			raw = req.Params.Arguments
		}
		args, err := parseArguments(raw)
		if err != nil {
			return ErrorResult(err.Error()), nil
		}

		for _, prop := range cfg.ExtraProperties {
			if v, ok := args[prop.Name]; ok {
				ctx = context.WithValue(ctx, prop.ContextKey, v)
				delete(args, prop.Name)
			}
		}

		if err := DecodeArguments(in, args); err != nil {
			return ErrorResult(err.Error()), nil
		}
		marshaled, err := json.Marshal(args)
		if err != nil {
			return nil, err
		}
		msg := newReq()
		if msg == nil {
			// n.b. a server-side bug, but still a tool result like the other
			// internal errors here; the message name stays out of client text.
			return ErrorResult("internal error: request message could not be constructed"), nil
		}
		if err := (protojson.UnmarshalOptions{DiscardUnknown: true}).Unmarshal(marshaled, msg); err != nil {
			return ErrorResult(err.Error()), nil
		}

		resp, err := call(ctx, msg)
		if err != nil {
			return StatusResult(err), nil
		}
		if resp == nil {
			return ErrorResult("internal error: handler returned no response"), nil
		}
		structured, err := EncodeMessage(resp)
		if err != nil {
			return nil, err
		}
		return JSONResult(structured), nil
	}
}

// parseArguments decodes raw tool arguments into a JSON object map.
func parseArguments(raw json.RawMessage) (map[string]any, error) {
	b := bytes.TrimSpace(raw)
	if len(b) == 0 || bytes.Equal(b, []byte("null")) {
		return map[string]any{}, nil
	}
	if b[0] != '{' {
		return nil, errors.New("arguments must be a JSON object")
	}
	var args map[string]any
	if err := json.Unmarshal(b, &args); err != nil {
		return nil, errors.New("arguments must be a JSON object: " + err.Error())
	}
	if args == nil {
		args = map[string]any{}
	}
	return args, nil
}
