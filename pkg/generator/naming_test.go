package generator

import (
	"fmt"
	"strings"
	"testing"

	. "github.com/onsi/gomega"

	"github.com/sgg/protoc-gen-go-mcp/pkg/gen"
)

// The naming option changes derived names in generated code; a configured
// (mcp.v1.tool_name) wins under every pattern.
func TestGenerateNaming(t *testing.T) {
	const longMethod = "GetEquityResearchReportForInstitutionalAndRetailClients"
	tests := []struct {
		naming gen.ToolNaming
		want   []string
	}{
		{gen.ToolNamingServiceMethod, []string{
			"get_dashboard",
			"ToolNamingService_GetWidget",
			gen.MangleHeadIfTooLong("ToolNamingService_"+longMethod, 64),
		}},
		{gen.ToolNamingMethodOnly, []string{
			"get_dashboard",
			"GetWidget",
			longMethod,
		}},
	}
	for _, tt := range tests {
		t.Run(tt.naming.String(), func(t *testing.T) {
			g := NewWithT(t)
			resp := runGenerator(g, tt.naming)
			g.Expect(resp.GetError()).To(BeEmpty())

			var src string
			for _, f := range resp.File {
				if strings.HasSuffix(f.GetName(), "tool_naming.pb.mcp.go") {
					src = f.GetContent()
				}
			}
			g.Expect(src).ToNot(BeEmpty(), "no output for tool_naming.proto")
			for _, name := range tt.want {
				g.Expect(src).To(ContainSubstring(fmt.Sprintf("Name: %q", name)))
			}
		})
	}
}
