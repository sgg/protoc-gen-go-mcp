package gen

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/sgg/protoc-gen-go-mcp/internal/mcptest"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protodesc"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/descriptorpb"

	pggmcp "github.com/sgg/protoc-gen-go-mcp/pkg/pggmcp/v1alpha1"
)

// methodSpec describes one method of a test service; a non-nil
// toolName sets the (pggmcp.v1alpha1.tool_name) option (including explicitly
// empty values).
type methodSpec struct {
	name     string
	toolName *string
	// annotations, when non-nil, sets (pggmcp.v1alpha1.tool_annotations).
	annotations *pggmcp.ToolAnnotations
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
		if m.toolName != nil || m.annotations != nil {
			opts := &descriptorpb.MethodOptions{}
			if m.toolName != nil {
				proto.SetExtension(opts, pggmcp.E_ToolName, *m.toolName)
			}
			if m.annotations != nil {
				proto.SetExtension(opts, pggmcp.E_ToolAnnotations, m.annotations)
			}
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
// a non-empty toolName sets the (pggmcp.v1alpha1.tool_name) option.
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
	// MCP spec (2026-07-28) tool names: 1-128 chars of A-Z a-z 0-9 _ - .
	valid := []string{
		"a", "_x", "9start", "-lead", "get_equity_research_report", "a-b_c9",
		"getUser", "DATA_EXPORT_v2", "admin.tools.list", "Get_Dashboard",
		strings.Repeat("a", 128),
	}
	for _, n := range valid {
		if err := ValidateToolName(n); err != nil {
			t.Errorf("ValidateToolName(%q) = %v, want nil", n, err)
		}
	}
	invalid := []string{"", "has space", "co:lon", "com,ma", "sl/ash", "ünicode", strings.Repeat("a", 129)}
	for _, n := range invalid {
		if err := ValidateToolName(n); err == nil {
			t.Errorf("ValidateToolName(%q) = nil, want error", n)
		}
	}
}

var allNamings = []ToolNaming{ToolNamingFullyQualified, ToolNamingServiceMethod, ToolNamingMethodOnly}

func TestToolNameForMethod(t *testing.T) {
	derived := map[ToolNaming]string{
		ToolNamingFullyQualified: "test_v1_TestService_DoThing",
		ToolNamingServiceMethod:  "TestService_DoThing",
		ToolNamingMethodOnly:     "DoThing",
	}
	for _, naming := range allNamings {
		t.Run(naming.String(), func(t *testing.T) {
			t.Run("unset uses pattern", func(t *testing.T) {
				sd := testService(t, map[string]string{"DoThing": ""})
				got, err := ToolNameForMethod(sd.Methods().Get(0), naming)
				if err != nil || got != derived[naming] {
					t.Errorf("ToolNameForMethod = (%q, %v), want (%q, nil)", got, err, derived[naming])
				}
			})
			t.Run("configured wins", func(t *testing.T) {
				sd := testService(t, map[string]string{"DoThing": "custom_name"})
				got, err := ToolNameForMethod(sd.Methods().Get(0), naming)
				if err != nil || got != "custom_name" {
					t.Errorf("ToolNameForMethod = (%q, %v), want (custom_name, nil)", got, err)
				}
			})
			t.Run("invalid configured is an error", func(t *testing.T) {
				sd := testService(t, map[string]string{"DoThing": "not valid"})
				got, err := ToolNameForMethod(sd.Methods().Get(0), naming)
				if err == nil {
					t.Fatalf("ToolNameForMethod = %q, want error", got)
				}
				if got != "" {
					t.Errorf("name on error = %q, want empty", got)
				}
				for _, want := range []string{"test.v1.TestService.DoThing", "(pggmcp.v1alpha1.tool_name)", `"not valid"`} {
					if !strings.Contains(err.Error(), want) {
						t.Errorf("error %q should mention %s", err, want)
					}
				}
			})
		})
	}
}

// Derived names are accepted up to the spec's 128-char limit and rejected
// beyond it.
func TestToolNameForMethod_Length(t *testing.T) {
	// 120-char method: fully_qualified is over 128, method_only is not.
	method := "Get" + strings.Repeat("X", 117)
	sd := testService(t, map[string]string{method: ""})
	m := sd.Methods().Get(0)

	got, err := ToolNameForMethod(m, ToolNamingMethodOnly)
	if err != nil || got != method {
		t.Errorf("method_only = (%q, %v), want (%q, nil)", got, err, method)
	}

	got, err = ToolNameForMethod(m, ToolNamingFullyQualified)
	if err == nil {
		t.Fatalf("fully_qualified = %q (len %d), want error", got, len(got))
	}
	for _, want := range []string{"test.v1.TestService." + method, "128", "(pggmcp.v1alpha1.tool_name)"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q should mention %s", err, want)
		}
	}

	// A configured name at exactly 128 chars is accepted.
	long := strings.Repeat("a", 128)
	sd = testService(t, map[string]string{method: long})
	if got, err := ToolNameForMethod(sd.Methods().Get(0), ToolNamingFullyQualified); err != nil || got != long {
		t.Errorf("configured 128-char name = (%q, %v), want it unchanged", got, err)
	}
}

func TestParseToolNaming(t *testing.T) {
	for _, naming := range allNamings {
		got, err := ParseToolNaming(naming.String())
		if err != nil || got != naming {
			t.Errorf("ParseToolNaming(%q) = (%v, %v), want (%v, nil)", naming.String(), got, err, naming)
		}
	}
	for _, s := range []string{"", "Service/Method", "FULLY_QUALIFIED"} {
		_, err := ParseToolNaming(s)
		if err == nil {
			t.Errorf("ParseToolNaming(%q) = nil error, want error", s)
			continue
		}
		for _, want := range []string{"fully_qualified", "service_method", "method_only"} {
			if !strings.Contains(err.Error(), want) {
				t.Errorf("error %q should list %s", err, want)
			}
		}
	}
}

// An invalid configured name fails the whole registration, even when it is
// not the first method.
func TestRegisterService_InvalidConfiguredNameError(t *testing.T) {
	sd := testServiceProto(t, "TestService", []methodSpec{
		{name: "AlphaThing"},
		{name: "BetaThing", toolName: proto.String("Bad Name")},
	})
	var err error
	session := mcptest.Connect(t, func(s *mcp.Server) {
		err = RegisterService(s, sd, nil, RegisterServiceOptions{})
	})
	if err == nil || !strings.Contains(err.Error(), "BetaThing") {
		t.Fatalf("RegisterService error = %v, want one mentioning BetaThing", err)
	}
	if tools := listTools(t, session); len(tools) != 0 {
		t.Errorf("a failed registration must register no tools, got %d", len(tools))
	}
}

func TestRegisterService_Naming(t *testing.T) {
	sd := testService(t, map[string]string{"DoThing": "", "Other": ""})
	tests := map[ToolNaming][]string{
		ToolNamingServiceMethod: {"TestService_DoThing", "TestService_Other"},
		ToolNamingMethodOnly:    {"DoThing", "Other"},
	}
	for naming, want := range tests {
		t.Run(naming.String(), func(t *testing.T) {
			tools := listTools(t, connectService(t, sd, nil, RegisterServiceOptions{Naming: naming}))
			var got []string
			for _, tool := range tools {
				got = append(got, tool.Name)
			}
			slices.Sort(got)
			if !slices.Equal(got, want) {
				t.Errorf("tool names = %v, want %v", got, want)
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
	// And ToolNameForMethod rejects it rather than falling back.
	if got, err := ToolNameForMethod(sd.Methods().Get(0), ToolNamingFullyQualified); err == nil {
		t.Errorf("ToolNameForMethod = %q, want error for an explicitly empty option", got)
	}
}

// A configured name squatting on a later method's derived name is a
// duplicate like any other.
func TestRegisterService_ConfiguredNameSquatsDerivedError(t *testing.T) {
	sd := testServiceProto(t, "TestService", []methodSpec{
		{name: "Alpha", toolName: proto.String("test_v1_TestService_Beta")},
		{name: "Beta"},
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

// The final name, after NamePrefix, must still be a valid MCP tool name.
func TestRegisterService_InvalidPrefixedNameError(t *testing.T) {
	sd := testService(t, map[string]string{"DoThing": ""})
	for name, prefix := range map[string]string{
		"invalid character": "my prefix",
		"too long":          strings.Repeat("p", 110), // + "_test_v1_TestService_DoThing" > 128
	} {
		t.Run(name, func(t *testing.T) {
			var err error
			session := mcptest.Connect(t, func(s *mcp.Server) {
				err = RegisterService(s, sd, nil, RegisterServiceOptions{NamePrefix: prefix})
			})
			if err == nil || !strings.Contains(err.Error(), "test.v1.TestService.DoThing") {
				t.Fatalf("RegisterService error = %v, want one naming the method", err)
			}
			if tools := listTools(t, session); len(tools) != 0 {
				t.Errorf("a failed registration must register no tools, got %d", len(tools))
			}
		})
	}
}
