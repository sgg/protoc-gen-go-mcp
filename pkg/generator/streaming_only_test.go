package generator

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path"
	"strconv"
	"testing"

	. "github.com/onsi/gomega"
	"google.golang.org/protobuf/compiler/protogen"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/descriptorpb"
	"google.golang.org/protobuf/types/pluginpb"
)

// generateFor runs the generator over one synthetic file whose services are
// given as service name -> method name -> (clientStreaming, serverStreaming).
func generateFor(g Gomega, services map[string]map[string][2]bool) *pluginpb.CodeGeneratorResponse {
	var svcs []*descriptorpb.ServiceDescriptorProto
	for name, methods := range services {
		svc := &descriptorpb.ServiceDescriptorProto{Name: proto.String(name)}
		for m, streams := range methods {
			svc.Method = append(svc.Method, &descriptorpb.MethodDescriptorProto{
				Name:            proto.String(m),
				InputType:       proto.String(".synthetic.Msg"),
				OutputType:      proto.String(".synthetic.Msg"),
				ClientStreaming: proto.Bool(streams[0]),
				ServerStreaming: proto.Bool(streams[1]),
			})
		}
		svcs = append(svcs, svc)
	}
	req := &pluginpb.CodeGeneratorRequest{
		FileToGenerate: []string{"synthetic.proto"},
		Parameter:      proto.String("paths=source_relative"),
		ProtoFile: []*descriptorpb.FileDescriptorProto{{
			Name:        proto.String("synthetic.proto"),
			Package:     proto.String("synthetic"),
			Syntax:      proto.String("proto3"),
			Options:     &descriptorpb.FileOptions{GoPackage: proto.String("example.com/synthetic;synthetic")},
			MessageType: []*descriptorpb.DescriptorProto{{Name: proto.String("Msg")}},
			Service:     svcs,
		}},
	}
	plugin, err := protogen.Options{}.New(req)
	g.Expect(err).ToNot(HaveOccurred())
	for _, f := range plugin.Files {
		if f.Generate {
			NewFileGenerator(f, plugin).Generate("mcp")
		}
	}
	resp := plugin.Response()
	g.Expect(resp.GetError()).To(BeEmpty())
	return resp
}

// unusedImports parses src and returns the import paths no identifier refers to.
func unusedImports(g Gomega, name, src string) []string {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, name, src, parser.ParseComments)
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
	var unused []string
	for _, imp := range f.Imports {
		p, _ := strconv.Unquote(imp.Path.Value)
		local := path.Base(p)
		if imp.Name != nil {
			local = imp.Name.Name
		}
		if local == "mcp" || local == "runtime" || local == "json" || local == "context" || local == "grpc" {
			if !used[local] {
				unused = append(unused, p)
			}
		}
	}
	return unused
}

func TestStreamingOnlyService(t *testing.T) {
	t.Run("file with only streaming methods generates nothing", func(t *testing.T) {
		g := NewWithT(t)
		resp := generateFor(g, map[string]map[string][2]bool{
			"Stream": {"Watch": {false, true}, "Upload": {true, false}, "Chat": {true, true}},
		})
		g.Expect(resp.File).To(BeEmpty())
	})

	t.Run("streaming-only service next to a unary one is omitted", func(t *testing.T) {
		g := NewWithT(t)
		resp := generateFor(g, map[string]map[string][2]bool{
			"Stream": {"Watch": {false, true}},
			"Unary":  {"Get": {false, false}},
		})
		g.Expect(resp.File).To(HaveLen(1))
		src := resp.File[0].GetContent()
		g.Expect(src).To(ContainSubstring("RegisterUnaryHandler"))
		g.Expect(src).ToNot(ContainSubstring("Stream"))
		g.Expect(unusedImports(g, "out.go", src)).To(BeEmpty())
	})
}
