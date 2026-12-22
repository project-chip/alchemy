package overlay

import (
	"fmt"
	"strings"
	"testing"

	"github.com/project-chip/alchemy/asciidoc"
	"github.com/project-chip/alchemy/asciidoc/parse"
)

func TestConditionalUnions(t *testing.T) {
	for _, tc := range []struct {
		opener   string
		closer   string
		set      []asciidoc.AttributeName
		included bool
	}{
		{"ifdef::a+b[]", "endif::[]", []asciidoc.AttributeName{"a", "b"}, true},
		{"ifdef::a+b[]", "endif::[]", []asciidoc.AttributeName{"a"}, false},
		{"ifdef::a+b[]", "endif::[]", []asciidoc.AttributeName{"b"}, false},
		{"ifdef::a+b[]", "endif::[]", nil, false},
		{"ifdef::a+b[]", "endif::a+b[]", []asciidoc.AttributeName{"a", "b"}, true},
		{"ifndef::a+b[]", "endif::[]", []asciidoc.AttributeName{"a", "b"}, false},
		{"ifndef::a+b[]", "endif::[]", []asciidoc.AttributeName{"a"}, true},
		{"ifndef::a+b[]", "endif::[]", nil, true},
		{"ifdef::a,b,c[]", "endif::[]", []asciidoc.AttributeName{"a", "b", "c"}, true},
		{"ifdef::a,b,c[]", "endif::[]", []asciidoc.AttributeName{"c"}, true},
		{"ifdef::a,b,c[]", "endif::[]", nil, false},
		{"ifndef::a,b,c[]", "endif::[]", []asciidoc.AttributeName{"b"}, false},
		{"ifndef::a,b,c[]", "endif::[]", nil, true},
		{"ifdef::a[]", "endif::a[]", []asciidoc.AttributeName{"a"}, true},
		{"ifdef::a[]", "endif::a[]", nil, false},
		{"ifndef::a[]", "endif::[]", []asciidoc.AttributeName{"a"}, false},
		{"ifndef::a[]", "endif::[]", nil, true},
		// Empty names, which are never set, behave as in Asciidoctor.
		{"ifdef::a,[]", "endif::[]", []asciidoc.AttributeName{"a"}, true},
		{"ifdef::a,[]", "endif::[]", nil, false},
		{"ifdef::a,,b[]", "endif::[]", []asciidoc.AttributeName{"b"}, true},
		{"ifdef::,[]", "endif::[]", []asciidoc.AttributeName{"a"}, false},
		{"ifndef::,[]", "endif::[]", []asciidoc.AttributeName{"a"}, true},
		{"ifdef::a+[]", "endif::[]", []asciidoc.AttributeName{"a"}, false},
		{"ifndef::a+[]", "endif::[]", []asciidoc.AttributeName{"a"}, true},
	} {
		t.Run(fmt.Sprintf("%s %s set %v", tc.opener, tc.closer, tc.set), func(t *testing.T) {
			input := tc.opener + "\nInside.\n" + tc.closer + "\nOutside.\n"
			doc, err := parse.Raw(asciidoc.Path{}, []byte(input))
			if err != nil {
				t.Fatal(err)
			}
			reader, err := Build(testOverlayContext{}, doc, "", tc.set)
			if err != nil {
				t.Fatal(err)
			}
			want := "Outside.\n"
			if tc.included {
				want = "Inside.\n" + want
			}
			var got strings.Builder
			writeOverlaidText(reader, doc, doc.Children(), &got)
			if got.String() != want {
				t.Errorf("text = %q, want %q", got.String(), want)
			}
		})
	}
}

func writeOverlaidText(reader *Reader, parent asciidoc.Parent, elements asciidoc.Elements, out *strings.Builder) {
	for el := range reader.Iterate(parent, elements) {
		switch el := el.(type) {
		case *asciidoc.String:
			out.WriteString(el.Value)
		case *asciidoc.NewLine:
			out.WriteString("\n")
		case asciidoc.Parent:
			writeOverlaidText(reader, el, el.Children(), out)
		}
	}
}

type testOverlayContext struct{}

func (testOverlayContext) AddDocument(doc *asciidoc.Document) {}

func (testOverlayContext) ResolvePath(root string, path string) (asciidoc.Path, error) {
	return asciidoc.Path{}, fmt.Errorf("unexpected include of %s", path)
}

func (testOverlayContext) ShouldIncludeFile(path asciidoc.Path) bool {
	return false
}

func (testOverlayContext) IncludeFile(path asciidoc.Path, parent asciidoc.Parent) (*asciidoc.Document, error) {
	return nil, fmt.Errorf("unexpected include of %s", path.Relative)
}

func (testOverlayContext) MakeSectionName(reader asciidoc.Reader, section *asciidoc.Section, variables Variables) (string, error) {
	return "", nil
}

func (testOverlayContext) SectionName(section *asciidoc.Section) string {
	return ""
}

func (testOverlayContext) SetSectionName(section *asciidoc.Section, name string) {}

func (testOverlayContext) SectionLevel(section *asciidoc.Section) int {
	return 0
}

func (testOverlayContext) SetSectionLevel(section *asciidoc.Section, level int) {}

func (testOverlayContext) SetParent(parent *asciidoc.Document, child *asciidoc.Document) {}

var _ OverlayContext = testOverlayContext{}
