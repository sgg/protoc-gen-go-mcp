package gen

import (
	"context"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/sgg/protoc-gen-go-mcp/internal/mcptest"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protodesc"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/descriptorpb"

	mcpv1 "github.com/sgg/protoc-gen-go-mcp/pkg/mcpv1"
)

// methodSpec describes one method of a test service; a non-nil
// toolName sets the (mcp.v1.tool_name) option (including explicitly
// empty values).
type methodSpec struct {
	name     string
	toolName *string
}

// testServiceProto builds a dynamic service descriptor in declaration
// order.
func testServiceProto(t *testing.T, serviceName string, methods []methodSpec) protoreflect.ServiceDescriptor {
	t.Helper()
	var mdps []*descriptorpb.MethodDescriptorProto
	for _, m := range methods {
		mdp := &descriptorpb.MethodDescriptorProto{
			Name:       proto.String(m.name),
			InputType:  proto.String(".test.v1.Empty"),
			OutputType: proto.String(".test.v1.Empty"),
		}
		if m.toolName != nil {
			opts := &descriptorpb.MethodOptions{}
			proto.SetExtension(opts, mcpv1.E_ToolName, *m.toolName)
			mdp.Options = opts
		}
		mdps = append(mdps, mdp)
	}
	fdp := &descriptorpb.FileDescriptorProto{
		Name:    proto.String("test/v1/test.proto"),
		Package: proto.String("test.v1"),
		Syntax:  proto.String("proto3"),
		MessageType: []*descriptorpb.DescriptorProto{
			{Name: proto.String("Empty")},
		},
		Service: []*descriptorpb.ServiceDescriptorProto{
			{Name: proto.String(serviceName), Method: mdps},
		},
	}
	file, err := protodesc.NewFile(fdp, nil)
	if err != nil {
		t.Fatalf("protodesc.NewFile: %v", err)
	}
	return file.Services().Get(0)
}

// testService builds a TestService with methods in sorted-name order;
// a non-empty toolName sets the (mcp.v1.tool_name) option.
func testService(t *testing.T, methods map[string]string) protoreflect.ServiceDescriptor {
	t.Helper()
	names := make([]string, 0, len(methods))
	for n := range methods {
		names = append(names, n)
	}
	for i := len(names) - 1; i > 0; i-- {
		for j := 0; j < i; j++ {
			if names[j] > names[j+1] {
				names[j], names[j+1] = names[j+1], names[j]
			}
		}
	}
	var specs []methodSpec
	for _, name := range names {
		spec := methodSpec{name: name}
		if toolName := methods[name]; toolName != "" {
			spec.toolName = proto.String(toolName)
		}
		specs = append(specs, spec)
	}
	return testServiceProto(t, "TestService", specs)
}

func TestValidateToolName(t *testing.T) {
	valid := []string{"a", "_x", "get_equity_research_report", "a-b_c9", strings.Repeat("a", 64)}
	for _, n := range valid {
		if err := ValidateToolName(n); err != nil {
			t.Errorf("ValidateToolName(%q) = %v, want nil", n, err)
		}
	}
	// Uppercase is rejected deliberately: a lowercase-only configured
	// name can never resemble a derived "<Service>Service_<Method>"
	// name, so downstream de-mangling heuristics (aigw toolname.Short)
	// provably pass it through untouched.
	invalid := []string{"", "9start", "-lead", "has space", "dot.ted", "co:lon", "Get_Dashboard", "my_FooService_Bar", strings.Repeat("a", 65)}
	for _, n := range invalid {
		if err := ValidateToolName(n); err == nil {
			t.Errorf("ValidateToolName(%q) = nil, want error", n)
		}
	}
}

func TestToolNameForMethod(t *testing.T) {
	tests := []struct {
		name       string
		configured string
		want       string
	}{
		{"unset uses derived", "", "test_v1_TestService_DoThing"},
		{"configured wins", "custom_name", "custom_name"},
		{"invalid configured falls back to derived", "9not-valid", "test_v1_TestService_DoThing"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			sd := testService(t, map[string]string{"DoThing": tt.configured})
			got := ToolNameForMethod(sd.Methods().Get(0))
			if got != tt.want {
				t.Errorf("ToolNameForMethod = %q, want %q", got, tt.want)
			}
		})
	}
}

// Duplicate configured names within a service are an error, as in the static
// generator, and nothing is registered.
func TestRegisterService_DuplicateConfiguredNamesError(t *testing.T) {
	sd := testService(t, map[string]string{
		"AlphaThing": "same_name",
		"BetaThing":  "same_name",
	})
	var err error
	session := mcptest.Connect(t, func(s *mcp.Server) {
		err = RegisterService(s, sd, nil, RegisterServiceOptions{})
	})
	if err == nil {
		t.Fatal("expected a duplicate tool name error")
	}
	for _, want := range []string{`"same_name"`, "AlphaThing", "BetaThing"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q should mention %s", err, want)
		}
	}
	if tools := listTools(t, session); len(tools) != 0 {
		t.Errorf("a failed registration must register no tools, got %d", len(tools))
	}
}

// An explicitly authored empty tool name is "set" — ConfiguredToolName
// must report presence so the generator can reject it instead of
// treating it as unset (Codex finding).
func TestConfiguredToolName_ExplicitEmpty(t *testing.T) {
	sd := testServiceProto(t, "TestService", []methodSpec{{name: "DoThing", toolName: proto.String("")}})
	name, ok := ConfiguredToolName(sd.Methods().Get(0))
	if !ok || name != "" {
		t.Errorf(`ConfiguredToolName = (%q, %v), want ("", true) for an explicitly empty option`, name, ok)
	}
	if err := ValidateToolName(name); err == nil {
		t.Error("empty configured name must fail validation")
	}
	// And ToolNameForMethod falls back to the derived name.
	if got := ToolNameForMethod(sd.Methods().Get(0)); got != "test_v1_TestService_DoThing" {
		t.Errorf("ToolNameForMethod = %q, want derived fallback", got)
	}
}

// A configured name squatting on a later method's derived name is a
// duplicate like any other. Squatting requires the derived name to be
// lowercase, hence the lowercase service/method identifiers.
func TestRegisterService_ConfiguredNameSquatsDerivedError(t *testing.T) {
	sd := testServiceProto(t, "svc", []methodSpec{
		{name: "alpha", toolName: proto.String("test_v1_svc_beta")},
		{name: "beta"},
	})
	mcptest.Connect(t, func(s *mcp.Server) {
		if err := RegisterService(s, sd, nil, RegisterServiceOptions{}); err == nil {
			t.Error("expected a duplicate tool name error")
		}
	})
}

// Configured names flow through RegisterService for the normal case.
func TestRegisterService_ConfiguredName(t *testing.T) {
	sd := testService(t, map[string]string{"DoThing": "do_the_thing"})
	tools := listTools(t, connectService(t, sd, func(_ context.Context, _ protoreflect.MethodDescriptor, _ proto.Message) (proto.Message, error) {
		return nil, nil
	}, RegisterServiceOptions{}))
	if len(tools) != 1 || tools[0].Name != "do_the_thing" {
		t.Fatalf("expected tool do_the_thing, got %+v", tools)
	}
}
