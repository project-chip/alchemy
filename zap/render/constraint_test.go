package render

import (
	"maps"
	"testing"

	"github.com/beevik/etree"
	"github.com/project-chip/alchemy/matter"
	"github.com/project-chip/alchemy/matter/constraint"
	"github.com/project-chip/alchemy/matter/types"
)

func TestOctstrDerivedTypeLengthConstraint(t *testing.T) {
	exact := func(n int64) constraint.Constraint {
		return &constraint.ExactConstraint{Value: &constraint.IntLimit{Value: n}}
	}
	for _, test := range []struct {
		name       string
		baseType   types.BaseDataType
		constraint constraint.Constraint
		want       map[string]string
	}{
		{"octstr", types.BaseDataTypeOctStr, &constraint.RangeConstraint{Minimum: &constraint.IntLimit{Value: 1}, Maximum: &constraint.IntLimit{Value: 17}}, map[string]string{"length": "17", "minLength": "1"}},
		{"ipv6pre", types.BaseDataTypeIPv6Prefix, &constraint.RangeConstraint{Minimum: &constraint.IntLimit{Value: 1}, Maximum: &constraint.IntLimit{Value: 17}}, map[string]string{"length": "17", "minLength": "1"}},
		{"ipadr", types.BaseDataTypeIPAddress, constraint.Set{exact(4), exact(16)}, map[string]string{"length": "16", "minLength": "4"}},
		{"ipv4adr", types.BaseDataTypeIPv4Address, constraint.Set{exact(4)}, map[string]string{"length": "4", "minLength": "4"}},
		{"ipv6adr", types.BaseDataTypeIPv6Address, constraint.Set{exact(16)}, map[string]string{"length": "16", "minLength": "16"}},
		{"hwadr", types.BaseDataTypeHardwareAddress, constraint.Set{exact(6), exact(8)}, map[string]string{"length": "8", "minLength": "6"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			field := matter.NewField(nil, nil, types.EntityTypeAttribute)
			field.Name = "SyntheticAttribute"
			field.Type = types.NewDataType(test.baseType, types.DataTypeRankScalar)
			field.Quality = matter.NewQualityValue(matter.QualityNullable)
			field.Constraint = test.constraint
			element := etree.NewElement("attribute")
			newQualityTestRenderer(false).renderConstraint(element, matter.FieldSet{field}, field)
			got := make(map[string]string)
			for _, a := range element.Attr {
				got[a.Key] = a.Value
			}
			// These types are octet strings, so the constraint is on their length in bytes and not on a numeric value.
			if !maps.Equal(got, test.want) {
				t.Fatalf("attributes = %v, want %v", got, test.want)
			}
		})
	}
}
