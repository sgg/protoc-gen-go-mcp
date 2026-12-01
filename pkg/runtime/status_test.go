package runtime

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	. "github.com/onsi/gomega"
	"google.golang.org/genproto/googleapis/rpc/errdetails"
	spb "google.golang.org/genproto/googleapis/rpc/status"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/anypb"
)

type statusBody struct {
	Code    string           `json:"code"`
	Message string           `json:"message"`
	Details []map[string]any `json:"details"`
}

func decodeStatus(g Gomega, errText string) statusBody {
	var b statusBody
	g.Expect(json.Unmarshal([]byte(errText), &b)).To(Succeed(), errText)
	return b
}

// fixedStatusError is an error whose GRPCStatus returns a fixed, possibly nil,
// status.
type fixedStatusError struct{ st *status.Status }

func (e fixedStatusError) Error() string              { return "boom" }
func (e fixedStatusError) GRPCStatus() *status.Status { return e.st }

func TestStatusResult(t *testing.T) {
	text := func(g Gomega, err error) (string, bool) {
		res := StatusResult(err)
		g.Expect(res).ToNot(BeNil())
		g.Expect(res.Content).To(HaveLen(1))
		raw, mErr := res.Content[0].MarshalJSON()
		g.Expect(mErr).ToNot(HaveOccurred())
		var c struct{ Text string }
		g.Expect(json.Unmarshal(raw, &c)).To(Succeed())
		return c.Text, res.IsError
	}

	t.Run("plain error is UNKNOWN", func(t *testing.T) {
		g := NewWithT(t)
		txt, isErr := text(g, errors.New("boom"))
		g.Expect(isErr).To(BeTrue())
		b := decodeStatus(g, txt)
		g.Expect(b.Code).To(Equal("UNKNOWN"))
		g.Expect(b.Message).To(Equal("boom"))
	})

	// n.b. a nil or OK status takes the same path; status.FromError treats
	// both as carrying no status.
	t.Run("nil status is UNKNOWN, not a panic", func(t *testing.T) {
		g := NewWithT(t)
		txt, _ := text(g, fmt.Errorf("w: %w", fixedStatusError{}))
		b := decodeStatus(g, txt)
		g.Expect(b.Code).To(Equal("UNKNOWN"))
		g.Expect(b.Message).To(Equal("w: boom"))
	})

	t.Run("grpc status maps to the google.rpc.Code name", func(t *testing.T) {
		g := NewWithT(t)
		txt, _ := text(g, status.Error(codes.NotFound, "no such item"))
		b := decodeStatus(g, txt)
		g.Expect(b.Code).To(Equal("NOT_FOUND"))
		g.Expect(b.Message).To(Equal("no such item"))
	})

	t.Run("wrapped status keeps the outer message", func(t *testing.T) {
		g := NewWithT(t)
		txt, _ := text(g, fmt.Errorf("loading item: %w", status.Error(codes.NotFound, "x")))
		b := decodeStatus(g, txt)
		g.Expect(b.Code).To(Equal("NOT_FOUND"))
		g.Expect(b.Message).To(Equal("loading item: x"))
	})

	t.Run("custom status error text is kept whole", func(t *testing.T) {
		g := NewWithT(t)
		txt, _ := text(g, fmt.Errorf("w: %w", fixedStatusError{status.New(codes.NotFound, "missing")}))
		b := decodeStatus(g, txt)
		g.Expect(b.Code).To(Equal("NOT_FOUND"))
		g.Expect(b.Message).To(Equal("w: boom"))
	})

	t.Run("double wrapped status drops the rpc error prefix", func(t *testing.T) {
		g := NewWithT(t)
		inner := fmt.Errorf("loading item: %w", status.Error(codes.NotFound, "x"))
		txt, _ := text(g, fmt.Errorf("handling request: %w", inner))
		b := decodeStatus(g, txt)
		g.Expect(b.Code).To(Equal("NOT_FOUND"))
		g.Expect(b.Message).To(Equal("handling request: loading item: x"))
	})

	t.Run("wrapped status keeps details", func(t *testing.T) {
		g := NewWithT(t)
		st, err := status.New(codes.InvalidArgument, "bad").WithDetails(&errdetails.ErrorInfo{Reason: "R", Domain: "d"})
		g.Expect(err).ToNot(HaveOccurred())
		txt, _ := text(g, fmt.Errorf("validating: %w", st.Err()))
		b := decodeStatus(g, txt)
		g.Expect(b.Message).To(Equal("validating: bad"))
		g.Expect(b.Details).To(HaveLen(1))
		g.Expect(b.Details[0]).To(HaveKeyWithValue("reason", "R"))
	})

	t.Run("multiple details keep order and each type", func(t *testing.T) {
		g := NewWithT(t)
		st, err := status.New(codes.FailedPrecondition, "nope").WithDetails(
			&errdetails.ResourceInfo{ResourceType: "item", ResourceName: "items/1", Description: "locked"},
			&errdetails.ErrorInfo{Reason: "LOCKED", Domain: "example.com"},
			&errdetails.RetryInfo{},
		)
		g.Expect(err).ToNot(HaveOccurred())
		txt, _ := text(g, st.Err())
		b := decodeStatus(g, txt)
		g.Expect(b.Details).To(HaveLen(3))
		g.Expect(b.Details[0]).To(HaveKeyWithValue("@type", "type.googleapis.com/google.rpc.ResourceInfo"))
		g.Expect(b.Details[0]).To(HaveKeyWithValue("resourceName", "items/1"))
		g.Expect(b.Details[1]).To(HaveKeyWithValue("@type", "type.googleapis.com/google.rpc.ErrorInfo"))
		g.Expect(b.Details[1]).To(HaveKeyWithValue("reason", "LOCKED"))
		g.Expect(b.Details[2]).To(HaveKeyWithValue("@type", "type.googleapis.com/google.rpc.RetryInfo"))
	})

	t.Run("html characters are not escaped", func(t *testing.T) {
		g := NewWithT(t)
		txt, _ := text(g, status.Error(codes.InvalidArgument, "a<b && c>d"))
		g.Expect(txt).To(ContainSubstring("a<b && c>d"))
		g.Expect(txt).ToNot(ContainSubstring(`\u003c`))
	})

	t.Run("registered detail is rendered with its fields", func(t *testing.T) {
		g := NewWithT(t)
		st, err := status.New(codes.InvalidArgument, "bad").WithDetails(&errdetails.BadRequest{
			FieldViolations: []*errdetails.BadRequest_FieldViolation{{Field: "name", Description: "required"}},
		})
		g.Expect(err).ToNot(HaveOccurred())
		txt, _ := text(g, st.Err())
		b := decodeStatus(g, txt)
		g.Expect(b.Code).To(Equal("INVALID_ARGUMENT"))
		g.Expect(b.Details).To(HaveLen(1))
		g.Expect(b.Details[0]).To(HaveKeyWithValue("@type", "type.googleapis.com/google.rpc.BadRequest"))
		g.Expect(b.Details[0]).To(HaveKey("fieldViolations"))
	})

	t.Run("detail with an unregistered type still yields valid JSON with @type", func(t *testing.T) {
		g := NewWithT(t)
		st := status.FromProto(&spb.Status{
			Code:    int32(codes.Internal),
			Message: "oops",
			Details: []*anypb.Any{{TypeUrl: "type.googleapis.com/unknown.Type", Value: []byte{1, 2}}},
		})
		txt, _ := text(g, st.Err())
		b := decodeStatus(g, txt)
		g.Expect(b.Code).To(Equal("INTERNAL"))
		g.Expect(b.Details).To(HaveLen(1))
		g.Expect(b.Details[0]).To(HaveKeyWithValue("@type", "type.googleapis.com/unknown.Type"))
	})

	t.Run("nil error yields nil", func(t *testing.T) {
		NewWithT(t).Expect(StatusResult(nil)).To(BeNil())
	})
}

func TestStatusResult_AllGRPCCodes(t *testing.T) {
	cases := []struct {
		code codes.Code
		name string
	}{
		{codes.Canceled, "CANCELLED"}, //nolint:misspell // google.rpc.Code spells it this way
		{codes.Unknown, "UNKNOWN"},
		{codes.InvalidArgument, "INVALID_ARGUMENT"},
		{codes.DeadlineExceeded, "DEADLINE_EXCEEDED"},
		{codes.NotFound, "NOT_FOUND"},
		{codes.AlreadyExists, "ALREADY_EXISTS"},
		{codes.PermissionDenied, "PERMISSION_DENIED"},
		{codes.ResourceExhausted, "RESOURCE_EXHAUSTED"},
		{codes.FailedPrecondition, "FAILED_PRECONDITION"},
		{codes.Aborted, "ABORTED"},
		{codes.OutOfRange, "OUT_OF_RANGE"},
		{codes.Unimplemented, "UNIMPLEMENTED"},
		{codes.Internal, "INTERNAL"},
		{codes.Unavailable, "UNAVAILABLE"},
		{codes.DataLoss, "DATA_LOSS"},
		{codes.Unauthenticated, "UNAUTHENTICATED"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			g := NewWithT(t)
			res := StatusResult(status.Error(tc.code, "msg for "+tc.name))
			g.Expect(res.IsError).To(BeTrue())
			b := decodeStatus(g, res.Content[0].(*mcp.TextContent).Text)
			g.Expect(b.Code).To(Equal(tc.name))
			g.Expect(b.Message).To(Equal("msg for " + tc.name))
		})
	}
}

func TestStatusResult_MessageEdgeCases(t *testing.T) {
	for name, msg := range map[string]string{
		"empty":   "",
		"special": "quote \" backslash \\ newline \n tab \t unicode \u2603 <&>",
		"long":    strings.Repeat("x", 10000),
	} {
		t.Run(name, func(t *testing.T) {
			g := NewWithT(t)
			res := StatusResult(status.Error(codes.Internal, msg))
			b := decodeStatus(g, res.Content[0].(*mcp.TextContent).Text)
			g.Expect(b.Code).To(Equal("INTERNAL"))
			g.Expect(b.Message).To(Equal(msg))
		})
	}
}

func TestStatusResult_ContextErrors(t *testing.T) {
	cases := map[string]struct {
		err  error
		code string
		msg  string
	}{
		"deadline exceeded":         {context.DeadlineExceeded, "DEADLINE_EXCEEDED", "deadline exceeded"},
		"canceled":                  {context.Canceled, "CANCELLED", "canceled"}, //nolint:misspell // google.rpc.Code spelling
		"wrapped deadline exceeded": {fmt.Errorf("calling backend: %w", context.DeadlineExceeded), "DEADLINE_EXCEEDED", "calling backend"},
		"wrapped canceled":          {fmt.Errorf("calling backend: %w", context.Canceled), "CANCELLED", "calling backend"}, //nolint:misspell
		// A real gRPC status is authoritative even if a context error is in the chain.
		"grpc status wins": {status.Error(codes.Unavailable, "backend down"), "UNAVAILABLE", "backend down"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			g := NewWithT(t)
			res := StatusResult(tc.err)
			g.Expect(res.IsError).To(BeTrue())
			b := decodeStatus(g, res.Content[0].(*mcp.TextContent).Text)
			g.Expect(b.Code).To(Equal(tc.code))
			g.Expect(b.Message).To(ContainSubstring(tc.msg))
		})
	}
}
