package generator

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path"
	"strconv"
	"testing"

	. "github.com/onsi/gomega"
	"github.com/sgg/protoc-gen-go-mcp/internal/protofixture"
	"github.com/sgg/protoc-gen-go-mcp/pkg/gen"
	"google.golang.org/protobuf/compiler/protogen"
	"google.golang.org/protobuf/types/pluginpb"
)

// runFixture runs the generator over a pkg/testdata/invalid proto and returns
// the response unchecked.
func runFixture(t *testing.T, g Gomega, name string) *pluginpb.CodeGeneratorResponse {
	plugin, err := protogen.Options{}.New(protofixture.Request(t, name))
	g.Expect(err).ToNot(HaveOccurred())
	for _, f := range plugin.Files {
		if f.Generate {
			NewFileGenerator(f, plugin, gen.ToolNamingFullyQualified).Generate("mcp")
		}
	}
	return plugin.Response()
}

func TestRejectsTopLevelWellKnownTypes(t *testing.T) {
	g := NewWithT(t)
	resp := runFixture(t, g, "wkt_types.proto")
	g.Expect(resp.GetError()).To(ContainSubstring("google.protobuf.Timestamp"))
	g.Expect(resp.GetError()).To(ContainSubstring("invalid.TimestampRequest.Get"))
}

// A file whose services are all streaming-only keeps its empty interfaces and
// no-op Register functions, and must not import packages only per-method code
// uses.
func TestStreamingOnlyFileGeneratesStubs(t *testing.T) {
	g := NewWithT(t)
	resp := runFixture(t, g, "streaming_only.proto")
	g.Expect(resp.GetError()).To(BeEmpty())
	g.Expect(resp.File).To(HaveLen(1))
	src := resp.File[0].GetContent()
	for _, want := range []string{"type StreamServer interface", "func RegisterStreamHandler(", "type StreamClient interface", "func ForwardToStreamClient("} {
		g.Expect(src).To(ContainSubstring(want))
	}

	f, err := parser.ParseFile(token.NewFileSet(), "out.go", src, 0)
	g.Expect(err).ToNot(HaveOccurred(), src)
	used := map[string]bool{}
	ast.Inspect(f, func(n ast.Node) bool {
		if sel, ok := n.(*ast.SelectorExpr); ok {
			if id, ok := sel.X.(*ast.Ident); ok {
				used[id.Name] = true
			}
		}
		return true
	})
	for _, imp := range f.Imports {
		p, err := strconv.Unquote(imp.Path.Value)
		g.Expect(err).ToNot(HaveOccurred())
		local := path.Base(p)
		if imp.Name != nil {
			local = imp.Name.Name
		}
		if local == "_" {
			continue
		}
		g.Expect(used).To(HaveKey(local), "import %s is unused:\n%s", p, src)
	}
}

// A derived name over the MCP limit fails generation instead of being
// shortened.
func TestRejectsOverlongDerivedToolName(t *testing.T) {
	g := NewWithT(t)
	resp := runFixture(t, g, "long_tool_name.proto")
	g.Expect(resp.GetError()).To(ContainSubstring("invalid.LongNames.GetTheExtremelyLong"))
	g.Expect(resp.GetError()).To(ContainSubstring("128"))
	g.Expect(resp.File).To(BeEmpty())
}
