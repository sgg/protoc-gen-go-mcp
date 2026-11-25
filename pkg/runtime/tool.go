package runtime

import (
	"encoding/json"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// Tool is the data describing one MCP tool: its name, description and raw
// JSON input/output schemas. Generated code and gen.ToolForMethod produce it;
// MCP converts it to the go-sdk type at registration time.
type Tool struct {
	Name            string
	Description     string
	RawInputSchema  json.RawMessage
	RawOutputSchema json.RawMessage
}

// MCP converts the tool to a go-sdk tool. OutputSchema is set only when the
// tool has one.
func (t Tool) MCP() *mcp.Tool {
	out := &mcp.Tool{
		Name:        t.Name,
		Description: t.Description,
		InputSchema: t.RawInputSchema,
	}
	if len(t.RawOutputSchema) > 0 {
		out.OutputSchema = t.RawOutputSchema
	}
	return out
}
