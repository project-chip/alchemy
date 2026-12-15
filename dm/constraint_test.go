package dm

import (
	"testing"

	"github.com/beevik/etree"
	"github.com/project-chip/alchemy/matter/constraint"
	"github.com/project-chip/alchemy/matter/types"
)

func TestOctstrDerivedTypeRangeConstraint(t *testing.T) {
	for _, test := range []struct {
		name     string
		baseType types.BaseDataType
	}{
		{"octstr", types.BaseDataTypeOctStr},
		{"ipv6pre", types.BaseDataTypeIPv6Prefix},
	} {
		t.Run(test.name, func(t *testing.T) {
			parent := etree.NewElement("attribute")
			con := &constraint.RangeConstraint{Minimum: &constraint.IntLimit{Value: 1}, Maximum: &constraint.IntLimit{Value: 17}}
			if err := renderConstraint(con, types.NewDataType(test.baseType, types.DataTypeRankScalar), parent, nil); err != nil {
				t.Fatal(err)
			}
			document := etree.NewDocument()
			document.SetRoot(parent)
			got, err := document.WriteToString()
			if err != nil {
				t.Fatal(err)
			}
			// An IPv6 prefix is an octet string of 1 to 17 bytes, so its range is a length range.
			want := `<attribute><constraint><lengthBetween><from value="1"/><to value="17"/></lengthBetween></constraint></attribute>`
			if got != want {
				t.Fatalf("rendered %s, want %s", got, want)
			}
		})
	}
}
