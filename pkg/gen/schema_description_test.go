package gen

import (
	"context"
	"testing"

	. "github.com/onsi/gomega"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protodesc"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/descriptorpb"
)

var dummySpan = []int32{1, 0, 1}

func field(name string, num int32, typ descriptorpb.FieldDescriptorProto_Type, label descriptorpb.FieldDescriptorProto_Label, typeName string) *descriptorpb.FieldDescriptorProto {
	f := &descriptorpb.FieldDescriptorProto{
		Name:     sp(name),
		Number:   i32p(num),
		Type:     ftp(typ),
		Label:    flp(label),
		JsonName: sp(name),
	}
	if typeName != "" {
		f.TypeName = sp(typeName)
	}
	return f
}

func loc(comment string, path ...int32) *descriptorpb.SourceCodeInfo_Location {
	return &descriptorpb.SourceCodeInfo_Location{Path: path, Span: dummySpan, LeadingComments: sp(comment)}
}

// commentedFile builds a file whose SourceCodeInfo documents most elements.
// Paths: 4 = message_type, 2 = field, 8 = oneof_decl, 6 = service, 2 = method.
func commentedFile(t *testing.T) protoreflect.FileDescriptor {
	t.Helper()
	const (
		opt = descriptorpb.FieldDescriptorProto_LABEL_OPTIONAL
		rep = descriptorpb.FieldDescriptorProto_LABEL_REPEATED
		str = descriptorpb.FieldDescriptorProto_TYPE_STRING
		msg = descriptorpb.FieldDescriptorProto_TYPE_MESSAGE
	)
	fdp := &descriptorpb.FileDescriptorProto{
		Name:    sp("test_comments.proto"),
		Package: sp("testcomments"),
		Syntax:  sp("proto3"),
		EnumType: []*descriptorpb.EnumDescriptorProto{{
			Name: sp("Priority"),
			Value: []*descriptorpb.EnumValueDescriptorProto{
				{Name: sp("LOW"), Number: i32p(0)},
				{Name: sp("HIGH"), Number: i32p(1)},
			},
		}},
		MessageType: []*descriptorpb.DescriptorProto{
			{ // 0
				Name: sp("MyMessage"),
				Field: []*descriptorpb.FieldDescriptorProto{
					field("title", 1, str, opt, ""),                                                                  // 0
					field("tags", 2, str, rep, ""),                                                                   // 1
					field("no_comment", 3, descriptorpb.FieldDescriptorProto_TYPE_BOOL, opt, ""),                     // 2
					field("priority", 4, descriptorpb.FieldDescriptorProto_TYPE_ENUM, opt, ".testcomments.Priority"), // 3
					field("nested", 5, msg, opt, ".testcomments.Inner"),                                              // 4
					field("inners", 6, msg, rep, ".testcomments.Inner"),                                              // 5
					field("labels", 7, msg, rep, ".testcomments.MyMessage.LabelsEntry"),                              // 6
					{ // 7
						Name: sp("by_name"), Number: i32p(8), Type: ftp(str), Label: flp(opt),
						JsonName: sp("byName"), OneofIndex: i32p(0),
					},
				},
				OneofDecl: []*descriptorpb.OneofDescriptorProto{{Name: sp("selector")}},
				NestedType: []*descriptorpb.DescriptorProto{{
					Name: sp("LabelsEntry"),
					Field: []*descriptorpb.FieldDescriptorProto{
						field("key", 1, str, opt, ""),
						field("value", 2, str, opt, ""),
					},
					Options: &descriptorpb.MessageOptions{MapEntry: proto.Bool(true)},
				}},
			},
			{ // 1
				Name:  sp("Inner"),
				Field: []*descriptorpb.FieldDescriptorProto{field("value", 1, str, opt, "")},
			},
		},
		Service: []*descriptorpb.ServiceDescriptorProto{{
			Name: sp("CommentService"),
			Method: []*descriptorpb.MethodDescriptorProto{{
				Name:       sp("Do"),
				InputType:  sp(".testcomments.MyMessage"),
				OutputType: sp(".testcomments.Inner"),
			}},
		}},
		SourceCodeInfo: &descriptorpb.SourceCodeInfo{
			Location: []*descriptorpb.SourceCodeInfo_Location{
				loc(" A test message.\n buf:lint:ignore FOO\n", 4, 0),
				loc(" The title of the item\n", 4, 0, 2, 0),
				loc(" Tags for categorization\n", 4, 0, 2, 1),
				// no_comment (field 2) has no location.
				loc(" The priority of the task\n", 4, 0, 2, 3),
				loc(" Nested inner message\n", 4, 0, 2, 4),
				loc(" Many inners\n", 4, 0, 2, 5),
				loc(" User-defined labels\n", 4, 0, 2, 6),
				loc(" Select by name\n", 4, 0, 2, 7),
				loc(" How to pick the target\n", 4, 0, 8, 0),
				loc(" An inner message\n", 4, 1),
				loc(" The inner value\n", 4, 1, 2, 0),
				loc(" Does the thing.\n", 6, 0, 2, 0),
			},
		},
	}
	file, err := protodesc.NewFile(fdp, nil)
	if err != nil {
		t.Fatalf("protodesc.NewFile: %v", err)
	}
	return file
}

func TestSchemaDescriptions_Fields(t *testing.T) {
	md := commentedFile(t).Messages().ByName("MyMessage")
	schemaFor := func(name protoreflect.Name) map[string]any {
		return FieldSchema(md.Fields().ByName(name), SchemaOptions{})
	}

	t.Run("scalar", func(t *testing.T) {
		NewWithT(t).Expect(schemaFor("title")["description"]).To(Equal("The title of the item"))
	})

	t.Run("no comment means no description", func(t *testing.T) {
		NewWithT(t).Expect(schemaFor("no_comment")).ToNot(HaveKey("description"))
	})

	t.Run("enum carries only the field comment", func(t *testing.T) {
		NewWithT(t).Expect(schemaFor("priority")["description"]).To(Equal("The priority of the task"))
	})

	t.Run("repeated scalar: description on the array, not items", func(t *testing.T) {
		g := NewWithT(t)
		s := schemaFor("tags")
		g.Expect(s["type"]).To(Equal("array"))
		g.Expect(s["description"]).To(Equal("Tags for categorization"))
		g.Expect(s["items"]).ToNot(HaveKey("description"))
	})

	t.Run("message field: field comment then message comment", func(t *testing.T) {
		NewWithT(t).Expect(schemaFor("nested")["description"]).To(Equal("Nested inner message\n\nAn inner message"))
	})

	t.Run("repeated message: field comment on array, message comment on items", func(t *testing.T) {
		g := NewWithT(t)
		s := schemaFor("inners")
		g.Expect(s["description"]).To(Equal("Many inners"))
		g.Expect(s["items"].(map[string]any)["description"]).To(Equal("An inner message"))
	})

	t.Run("map", func(t *testing.T) {
		g := NewWithT(t)
		s := schemaFor("labels")
		g.Expect(s["type"]).To(Equal("object"))
		g.Expect(s["description"]).To(Equal("User-defined labels"))
	})
}

func TestSchemaDescriptions_Message(t *testing.T) {
	g := NewWithT(t)
	s := MessageSchema(commentedFile(t).Messages().ByName("MyMessage"), SchemaOptions{})

	// CleanComment strips the buf:lint line.
	g.Expect(s["description"]).To(Equal("A test message."))

	wrapper := s["properties"].(map[string]any)["selector"].(map[string]any)
	g.Expect(wrapper["description"]).To(HavePrefix("How to pick the target\n\nExactly one of the \"selector\" group."))

	member := wrapper["properties"].(*orderedMap).vals["by_name"].(map[string]any)
	g.Expect(member["description"]).To(Equal("Select by name\n\nThe value when which=\"by_name\"."))
}

func TestSchemaDescriptions_NoSourceCodeInfo(t *testing.T) {
	g := NewWithT(t)
	fdp := &descriptorpb.FileDescriptorProto{
		Name:    sp("test_no_sci.proto"),
		Package: sp("testnosci"),
		Syntax:  sp("proto3"),
		MessageType: []*descriptorpb.DescriptorProto{{
			Name: sp("Simple"),
			Field: []*descriptorpb.FieldDescriptorProto{
				field("name", 1, descriptorpb.FieldDescriptorProto_TYPE_STRING, descriptorpb.FieldDescriptorProto_LABEL_OPTIONAL, ""),
			},
		}},
	}
	file, err := protodesc.NewFile(fdp, nil)
	g.Expect(err).ToNot(HaveOccurred())
	md := file.Messages().Get(0)

	g.Expect(MessageSchema(md, SchemaOptions{})).ToNot(HaveKey("description"))
	g.Expect(FieldSchema(md.Fields().ByName("name"), SchemaOptions{})).ToNot(HaveKey("description"))
}

func TestRegisterService_DefaultsDescriptionToMethodComment(t *testing.T) {
	sd := commentedFile(t).Services().ByName("CommentService")
	noop := func(context.Context, protoreflect.MethodDescriptor, proto.Message) (proto.Message, error) {
		return nil, nil
	}

	for _, tc := range []struct {
		name     string
		provider func(protoreflect.MethodDescriptor) string
		want     string
	}{
		{"source comment when no provider", nil, "Does the thing."},
		{"provider overrides", func(protoreflect.MethodDescriptor) string { return "custom" }, "custom"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			g := NewWithT(t)
			s := connectService(t, sd, noop, RegisterServiceOptions{CommentProvider: tc.provider})
			tools := listTools(t, s)
			g.Expect(tools).To(HaveLen(1))
			g.Expect(tools[0].Description).To(Equal(tc.want))
		})
	}
}
