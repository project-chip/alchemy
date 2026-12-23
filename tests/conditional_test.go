package tests

import (
	"slices"
	"strings"
	"testing"

	"github.com/project-chip/alchemy/asciidoc"
	"github.com/project-chip/alchemy/asciidoc/parse"
)

func TestConditionalAttributeUnions(t *testing.T) {
	for _, tc := range []struct {
		name  string
		input string
		want  []string
	}{
		{"all of two", "ifdef::a+b[]\nx\nendif::[]\n", []string{"ifdef::a+b[]", "endif::[]"}},
		{"all of three", "ifdef::a+b+c[]\nx\nendif::[]\n", []string{"ifdef::a+b+c[]", "endif::[]"}},
		{"all of with hyphenated names", "ifdef::deprecate-im-revision-field+inline-jitter-encoding[]\nx\nendif::[]\n", []string{"ifdef::deprecate-im-revision-field+inline-jitter-encoding[]", "endif::[]"}},
		{"ifndef all of", "ifndef::a+b[]\nx\nendif::[]\n", []string{"ifndef::a+b[]", "endif::[]"}},
		{"endif all of", "ifdef::a+b[]\nx\nendif::a+b[]\n", []string{"ifdef::a+b[]", "endif::a+b[]"}},
		{"any of two", "ifdef::a,b[]\nx\nendif::[]\n", []string{"ifdef::a,b[]", "endif::[]"}},
		{"any of three", "ifdef::a,b,c[]\nx\nendif::a,b,c[]\n", []string{"ifdef::a,b,c[]", "endif::a,b,c[]"}},
		{"ifndef any of", "ifndef::a,b,c[]\nx\nendif::[]\n", []string{"ifndef::a,b,c[]", "endif::[]"}},
		{"single name", "ifdef::a[]\nx\nendif::a[]\n", []string{"ifdef::a[]", "endif::a[]"}},
		{"ifndef single name", "ifndef::a[]\nx\nendif::[]\n", []string{"ifndef::a[]", "endif::[]"}},
		// Asciidoctor accepts an empty name next to a separator, but here it is not a conditional.
		{"any of trailing separator", "ifdef::a,[]\n", nil},
		{"any of leading separator", "ifdef::,a[]\n", nil},
		{"any of doubled separator", "ifndef::a,,b[]\n", nil},
		{"any of separator only", "ifdef::,[]\n", nil},
		{"all of trailing separator", "ifdef::a+[]\n", nil},
		{"all of separator only", "ifndef::+[]\n", nil},
		{"no target", "ifdef::[]\n", nil},
		// As in Asciidoctor, the target has no spaces.
		{"space after separator", "ifdef::a, b[]\n", nil},
		{"space before separator", "ifdef::a ,b[]\n", nil},
		{"spaces around all of separator", "ifdef::a + b[]\n", nil},
		{"space instead of separator", "ifdef::a b[]\n", nil},
		{"space before brackets", "ifdef::a []\n", nil},
		// Asciidoctor splits a mix of "," and "+" on the first one, but here neither form is a conditional.
		{"all of then any of", "ifdef::a+b,c[]\n", nil},
		{"any of then all of", "ifdef::a,b+c[]\n", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			doc, err := parse.Raw(asciidoc.Path{}, []byte(tc.input))
			if err != nil {
				t.Fatal(err)
			}
			got := describeConditionals(doc.Children(), nil)
			if !slices.Equal(got, tc.want) {
				t.Errorf("conditionals = %q, want %q", got, tc.want)
			}
		})
	}
}

func describeConditionals(elements asciidoc.Elements, out []string) []string {
	for _, el := range elements {
		var directive string
		var names asciidoc.AttributeNames
		var union asciidoc.ConditionalUnion
		switch el := el.(type) {
		case *asciidoc.IfDef:
			directive, names, union = "ifdef", el.Attributes, el.Union
		case *asciidoc.IfNDef:
			directive, names, union = "ifndef", el.Attributes, el.Union
		case *asciidoc.EndIf:
			directive, names, union = "endif", el.Attributes, el.Union
		case asciidoc.Parent:
			out = describeConditionals(el.Children(), out)
			continue
		default:
			continue
		}
		separator := ","
		if union == asciidoc.ConditionalUnionAll {
			separator = "+"
		}
		var s []string
		for _, name := range names {
			s = append(s, string(name))
		}
		out = append(out, directive+"::"+strings.Join(s, separator)+"[]")
	}
	return out
}
