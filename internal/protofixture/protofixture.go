// Package protofixture compiles the .proto files in pkg/testdata/invalid at
// test time. Those protos are deliberately unacceptable to the generator, so
// they live outside the buf module and have no checked-in generated code.
package protofixture

import (
	"context"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/bufbuild/protocompile"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protodesc"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/pluginpb"
)

// Compile compiles pkg/testdata/invalid/<name>.
func Compile(t testing.TB, name string) protoreflect.FileDescriptor {
	t.Helper()
	_, here, _, _ := runtime.Caller(0)
	c := protocompile.Compiler{
		Resolver: protocompile.WithStandardImports(&protocompile.SourceResolver{
			ImportPaths: []string{filepath.Join(filepath.Dir(here), "../../pkg/testdata/invalid")},
		}),
	}
	files, err := c.Compile(context.Background(), name)
	if err != nil {
		t.Fatalf("compile %s: %v", name, err)
	}
	return files[0]
}

// Service returns the named service from the compiled fixture.
func Service(t testing.TB, file, service string) protoreflect.ServiceDescriptor {
	t.Helper()
	sd := Compile(t, file).Services().ByName(protoreflect.Name(service))
	if sd == nil {
		t.Fatalf("%s has no service %s", file, service)
	}
	return sd
}

// Request builds a plugin request that generates the fixture.
func Request(t testing.TB, name string) *pluginpb.CodeGeneratorRequest {
	t.Helper()
	req := &pluginpb.CodeGeneratorRequest{
		FileToGenerate: []string{name},
		Parameter:      proto.String("paths=source_relative"),
	}
	seen := map[string]bool{}
	var add func(protoreflect.FileDescriptor)
	add = func(fd protoreflect.FileDescriptor) {
		if seen[fd.Path()] {
			return
		}
		seen[fd.Path()] = true
		for i := range fd.Imports().Len() {
			add(fd.Imports().Get(i).FileDescriptor)
		}
		req.ProtoFile = append(req.ProtoFile, protodesc.ToFileDescriptorProto(fd))
	}
	add(Compile(t, name))
	return req
}
