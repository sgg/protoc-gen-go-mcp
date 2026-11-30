package generator

import (
	"testing"

	. "github.com/onsi/gomega"
	"github.com/sgg/protoc-gen-go-mcp/internal/protofixture"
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
			NewFileGenerator(f, plugin).Generate("mcp")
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

func TestStreamingOnlyFileGeneratesNothing(t *testing.T) {
	g := NewWithT(t)
	resp := runFixture(t, g, "streaming_only.proto")
	g.Expect(resp.GetError()).To(BeEmpty())
	g.Expect(resp.File).To(BeEmpty())
}
