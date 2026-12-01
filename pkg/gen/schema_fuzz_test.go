package gen

import (
	"testing"
)

func FuzzCleanComment(f *testing.F) {
	f.Add("")
	f.Add("A simple comment.")
	f.Add("buf:lint:FIELD_LOWER_SNAKE_CASE\nActual comment here.")
	f.Add("@ignore-comment something\nKeep this line.")
	f.Add("buf:lint:FOO\nbuf:lint:BAR\n@ignore-comment baz\nReal comment.")
	f.Add("no special prefixes at all")
	f.Add("\n\n\n")
	f.Add("buf:lint:")
	f.Add("@ignore-comment")
	f.Add("  buf:lint:INDENTED")

	f.Fuzz(func(t *testing.T, comment string) {
		// Must never panic
		_ = CleanComment(comment)
	})
}
