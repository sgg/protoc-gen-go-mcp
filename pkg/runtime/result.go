package runtime

import (
	"encoding/json"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// JSONResult returns a successful result carrying b as both text content and
// structured content. b must be JSON-encoded; it is copied.
func JSONResult(b []byte) *mcp.CallToolResult {
	return &mcp.CallToolResult{
		Content:           []mcp.Content{&mcp.TextContent{Text: string(b)}},
		StructuredContent: json.RawMessage(append([]byte(nil), b...)),
	}
}

// ErrorResult returns a tool-level error result with msg as its text. Tool
// errors are results (IsError) rather than protocol errors so the model sees
// them and can correct itself.
func ErrorResult(msg string) *mcp.CallToolResult {
	return &mcp.CallToolResult{
		Content: []mcp.Content{&mcp.TextContent{Text: msg}},
		IsError: true,
	}
}
