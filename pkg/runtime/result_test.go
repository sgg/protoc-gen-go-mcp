package runtime

import (
	"encoding/json"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	. "github.com/onsi/gomega"
)

func TestJSONResult(t *testing.T) {
	g := NewWithT(t)

	payload := []byte(`{"id":"42","name":"thing"}`)
	result := JSONResult(payload)

	g.Expect(result.IsError).To(BeFalse())
	g.Expect(result.Content).To(HaveLen(1))
	g.Expect(result.Content[0].(*mcp.TextContent).Text).To(Equal(string(payload)))
	g.Expect(result.StructuredContent).To(Equal(json.RawMessage(payload)))

	// The caller may reuse its buffer: the structured copy must not alias it.
	payload[2] = 'X'
	g.Expect(string(result.StructuredContent.(json.RawMessage))).To(Equal(`{"id":"42","name":"thing"}`))
}
