package runtime

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	rpccode "google.golang.org/genproto/googleapis/rpc/code"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/types/known/anypb"
)

// grpcStatusError is an error that carries a gRPC status, which is how
// status.FromError finds one through wrapping.
type grpcStatusError interface {
	error
	GRPCStatus() *status.Status
}

// StatusResult converts an error from a gRPC call or handler into an IsError
// tool result whose text is {"code","message","details"}. The code is the
// google.rpc.Code name (UNKNOWN for errors that carry no status, except context
// deadline and cancellation errors, which map to their own codes). Wrapped
// status errors keep their wrapping context but not the repeated
// "rpc error: code = ... desc =" text. StatusResult(nil) returns nil.
func StatusResult(err error) *mcp.CallToolResult {
	if err == nil {
		return nil
	}

	code, message := int32(codes.Unknown), err.Error()
	var details []*anypb.Any
	var st *status.Status
	if gs, ok := errors.AsType[grpcStatusError](err); ok {
		st = gs.GRPCStatus()
	}
	// n.b. a nil or OK status on an error has no sensible code (st.Err() would
	// be nil); like status.FromError, treat it as carrying no status.
	if st.Code() != codes.OK {
		p := st.Proto()
		code, details = p.GetCode(), p.GetDetails()
		// n.b. wrapping adds context around "rpc error: code = X desc = msg",
		// which repeats the code field. Keep the context and the bare message.
		message = strings.Replace(err.Error(), st.Err().Error(), p.GetMessage(), 1)
	} else if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
		// Handlers that return ctx.Err() carry no gRPC status; map them the way
		// gRPC itself does. The full error text (including wrapping) is kept.
		code = int32(status.FromContextError(err).Code())
	}

	name, known := rpccode.Code_name[code]
	if !known {
		name = fmt.Sprintf("CODE_%d", code)
	}
	body := struct {
		Code    string            `json:"code"`
		Message string            `json:"message"`
		Details []json.RawMessage `json:"details,omitempty"`
	}{Code: name, Message: message}
	for _, d := range details {
		body.Details = append(body.Details, renderDetail(d))
	}

	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if mErr := enc.Encode(body); mErr != nil {
		return ErrorResult("Error: " + err.Error())
	}
	return ErrorResult(strings.TrimSuffix(buf.String(), "\n"))
}

// renderDetail renders a status detail as protojson, or as just its @type when
// the type is not registered in this binary.
func renderDetail(d *anypb.Any) json.RawMessage {
	if b, err := protojson.Marshal(d); err == nil {
		return b
	}
	b, _ := json.Marshal(map[string]string{"@type": d.GetTypeUrl()})
	return b
}
