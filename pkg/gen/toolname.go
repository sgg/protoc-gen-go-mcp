package gen

import (
	"fmt"
	"regexp"
	"strings"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/descriptorpb"

	pggmcp "github.com/sgg/protoc-gen-go-mcp/pkg/pggmcp/v1alpha1"
)

// MaxToolNameLength is the MCP specification's tool name length limit.
const MaxToolNameLength = 128

// validToolName follows the MCP specification's tool name rules
// (2026-07-28, server/tools#tool-names): 1 to 128 characters, only ASCII
// letters, digits, underscore, hyphen and dot. Names are case-sensitive.
var validToolName = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,128}$`)

// ValidateToolName reports whether name is a valid MCP tool name.
func ValidateToolName(name string) error {
	if len(name) > MaxToolNameLength {
		return fmt.Errorf("invalid tool name %q: %d characters, over the MCP limit of %d", name, len(name), MaxToolNameLength)
	}
	if !validToolName.MatchString(name) {
		return fmt.Errorf("invalid tool name %q: must be 1-%d characters of A-Z, a-z, 0-9, '_', '-' and '.'", name, MaxToolNameLength)
	}
	return nil
}

// ConfiguredToolName returns the (pggmcp.v1alpha1.tool_name) option on the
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
	if !proto.HasExtension(opts, pggmcp.E_ToolName) {
		return "", false
	}
	name, _ := proto.GetExtension(opts, pggmcp.E_ToolName).(string)
	return name, true
}

// ToolNaming selects how a tool name is derived for a method that has no
// (pggmcp.v1alpha1.tool_name) option. The zero value is ToolNamingFullyQualified.
type ToolNaming int

const (
	// ToolNamingFullyQualified uses the method's full proto name with
	// dots replaced by underscores: "pkg_v1_ReportService_GetReport".
	ToolNamingFullyQualified ToolNaming = iota
	// ToolNamingServiceMethod uses "<Service>_<Method>":
	// "ReportService_GetReport". Same-named services in different
	// packages produce the same names.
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
// (pggmcp.v1alpha1.tool_name) option when set, otherwise the name derived by
// naming. A set but invalid option (including an explicitly empty one), or
// a derived name over MaxToolNameLength, is an error, so neither the
// generator nor dynamic registration publishes a name outside the MCP
// specification.
func ToolNameForMethod(method protoreflect.MethodDescriptor, naming ToolNaming) (string, error) {
	if name, ok := ConfiguredToolName(method); ok {
		if err := ValidateToolName(name); err != nil {
			return "", fmt.Errorf("%s: (pggmcp.v1alpha1.tool_name): %w", method.FullName(), err)
		}
		return name, nil
	}
	var derived string
	switch naming {
	case ToolNamingFullyQualified:
		// Dots are valid in MCP tool names but rejected by some LLM
		// providers' function-name rules, so derived names use '_'.
		derived = strings.ReplaceAll(string(method.FullName()), ".", "_")
	case ToolNamingServiceMethod:
		derived = string(method.Parent().Name()) + "_" + string(method.Name())
	case ToolNamingMethodOnly:
		derived = string(method.Name())
	default:
		return "", fmt.Errorf("%s: unknown tool naming %v", method.FullName(), naming)
	}
	if err := ValidateToolName(derived); err != nil {
		return "", fmt.Errorf("%s: derived %s tool name: %w; set (pggmcp.v1alpha1.tool_name) or use a shorter naming pattern", method.FullName(), naming, err)
	}
	return derived, nil
}
