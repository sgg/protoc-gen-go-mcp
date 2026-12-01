package gen

import (
	"fmt"
	"regexp"
	"strings"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/descriptorpb"

	mcpv1 "github.com/sgg/protoc-gen-go-mcp/pkg/mcpv1"
)

// validToolName is lowercase snake/kebab case within every LLM
// provider's function-name rules (Gemini requires a leading letter or
// underscore, OpenAI restricts the charset, 64 is the strictest length
// limit). Lowercase is enforced deliberately: derived names keep proto
// casing, which is UpperCamel by proto style, so a lowercase-only
// configured name is not mistaken for a derived one by downstream
// de-mangling heuristics (e.g. aigw's toolname.Short). Services or rpcs
// named in lowercase, against proto style, can produce a derived name
// that looks configured, most easily under ToolNamingMethodOnly.
var validToolName = regexp.MustCompile(`^[a-z_][a-z0-9_-]{0,63}$`)

// ValidateToolName reports whether a configured tool name is usable on
// every LLM provider.
func ValidateToolName(name string) error {
	if !validToolName.MatchString(name) {
		return fmt.Errorf("invalid tool name %q: must match %s (lowercase letter or underscore first; lowercase alphanumerics, underscores and dashes; max 64 chars)", name, validToolName)
	}
	return nil
}

// ConfiguredToolName returns the (mcp.v1.tool_name) option on the
// method and whether it is set at all. Presence is reported separately
// from the value so an explicitly authored empty string is
// distinguishable from an absent option — the generator must reject
// the former. The value is returned as authored; ToolNameForMethod
// rejects an invalid one.
func ConfiguredToolName(method protoreflect.MethodDescriptor) (string, bool) {
	opts, ok := method.Options().(*descriptorpb.MethodOptions)
	if !ok || opts == nil {
		return "", false
	}
	if !proto.HasExtension(opts, mcpv1.E_ToolName) {
		return "", false
	}
	name, _ := proto.GetExtension(opts, mcpv1.E_ToolName).(string)
	return name, true
}

// ToolNaming selects how a tool name is derived for a method that has no
// (mcp.v1.tool_name) option. The zero value is ToolNamingFullyQualified.
type ToolNaming int

const (
	// ToolNamingFullyQualified uses the method's full proto name with
	// dots replaced by underscores: "pkg_v1_ReportService_GetReport".
	ToolNamingFullyQualified ToolNaming = iota
	// ToolNamingServiceMethod uses "<Service>_<Method>":
	// "ReportService_GetReport".
	ToolNamingServiceMethod
	// ToolNamingMethodOnly uses the method name: "GetReport". Names can
	// collide across services; services registered on the same server
	// must not share method names.
	ToolNamingMethodOnly
)

var toolNamingStrings = [...]string{
	ToolNamingFullyQualified: "fully_qualified",
	ToolNamingServiceMethod:  "service_method",
	ToolNamingMethodOnly:     "method_only",
}

// String returns the plugin option value for n.
func (n ToolNaming) String() string {
	if n >= 0 && int(n) < len(toolNamingStrings) {
		return toolNamingStrings[n]
	}
	return fmt.Sprintf("ToolNaming(%d)", int(n))
}

// ParseToolNaming parses a plugin option value: "fully_qualified",
// "service_method" or "method_only".
func ParseToolNaming(s string) (ToolNaming, error) {
	for n, name := range toolNamingStrings {
		if s == name {
			return ToolNaming(n), nil
		}
	}
	return 0, fmt.Errorf("unknown tool naming %q: must be fully_qualified, service_method or method_only", s)
}

// ToolNameForMethod resolves the MCP tool name for a method: the
// (mcp.v1.tool_name) option when set, otherwise the name derived by
// naming, hash-truncated to 64 chars. A set but invalid option (including
// an explicitly empty one) is an error, so neither the generator nor
// dynamic registration publishes a provider-rejected or unintended name.
func ToolNameForMethod(method protoreflect.MethodDescriptor, naming ToolNaming) (string, error) {
	if name, ok := ConfiguredToolName(method); ok {
		if err := ValidateToolName(name); err != nil {
			return "", fmt.Errorf("%s: (mcp.v1.tool_name): %w", method.FullName(), err)
		}
		return name, nil
	}
	var derived string
	switch naming {
	case ToolNamingFullyQualified:
		derived = strings.ReplaceAll(string(method.FullName()), ".", "_")
	case ToolNamingServiceMethod:
		derived = string(method.Parent().Name()) + "_" + string(method.Name())
	case ToolNamingMethodOnly:
		derived = string(method.Name())
	default:
		return "", fmt.Errorf("%s: unknown tool naming %v", method.FullName(), naming)
	}
	return MangleHeadIfTooLong(derived, 64), nil
}
