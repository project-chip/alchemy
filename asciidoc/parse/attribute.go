package parse

import (
	"fmt"

	"github.com/project-chip/alchemy/asciidoc"
)

type attributeValue struct {
	quote asciidoc.AttributeQuoteType
	value asciidoc.Elements
}

func extractAttributes(els []any, out []asciidoc.Attribute) ([]asciidoc.Attribute, error) {
	var err error
	for _, e := range els {
		switch e := e.(type) {
		case asciidoc.Attribute:
			out = append(out, e)
		case []asciidoc.Attribute:
			out = append(out, e...)
		case []any:
			out, err = extractAttributes(e, out)
		default:
			err = fmt.Errorf("unexpected value looking for attributes: %T", e)
		}
		if err != nil {
			return nil, err
		}
	}
	return out, nil
}

type conditionalAttributes struct {
	names []asciidoc.AttributeName
	union asciidoc.ConditionalUnion
}

// newConditionalAttributes takes the names of a conditional's target, each of which is nil if it is empty.
func newConditionalAttributes(first any, rest any, union asciidoc.ConditionalUnion) conditionalAttributes {
	name := func(n any) asciidoc.AttributeName {
		s, _ := n.(string)
		return asciidoc.AttributeName(s)
	}
	names := []asciidoc.AttributeName{name(first)}
	for _, n := range rest.([]any) {
		names = append(names, name(n))
	}
	return conditionalAttributes{names: names, union: union}
}

type crossReferenceBrackets struct {
	Label      asciidoc.Elements
	Attributes []asciidoc.Attribute
}
