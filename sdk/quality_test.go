package sdk

import (
	"testing"

	"github.com/project-chip/alchemy/errata"
	"github.com/project-chip/alchemy/matter"
	"github.com/project-chip/alchemy/matter/types"
)

func TestApplyErrataToFieldQuality(t *testing.T) {
	for _, test := range []struct {
		name     string
		override string
		want     matter.Quality
		wantErr  bool
	}{
		{"absent keeps the spec quality", "", matter.QualityNullable, false},
		{"lowercase none clears", "none", matter.QualityNone, false},
		{"capitalized None clears", "None", matter.QualityNone, false},
		{"whitespace around None clears", " None ", matter.QualityNone, false},
		{"letters replace", "F N", matter.QualityFixed | matter.QualityNonVolatile, false},
		{"word", "Nullable", matter.QualityNone, true},
		{"comma separated", "F, N", matter.QualityNone, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			field := matter.NewField(nil, nil, types.EntityTypeStructField)
			field.Quality = matter.NewQualityValue(matter.QualityNullable)
			err := (&patch{}).applyErrataToField(field, &errata.SDKType{Quality: test.override})
			if test.wantErr {
				if err == nil {
					t.Fatalf("quality override %q applied as %q, want an error", test.override, field.Quality.String())
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if !field.Quality.Is(test.want) || field.Quality.Invalid {
				t.Fatalf("quality = %+v, want %q", field.Quality, matter.NewQualityValue(test.want).String())
			}
		})
	}
}

func TestAddExtraAttributesQuality(t *testing.T) {
	for _, test := range []struct {
		name    string
		quality string
		want    matter.Quality
		wantErr bool
	}{
		{"letters", "N X", matter.QualityNonVolatile | matter.QualityNullable, false},
		{"none", "None", matter.QualityNone, false},
		{"word", "Nullable", matter.QualityNone, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			cluster := matter.NewCluster(nil)
			cluster.Name = "Synthetic"
			err := addExtraAttributes(cluster, &errata.SDKType{
				Attributes: map[string]*errata.SDKType{
					"ExtraAttribute": {Value: "0x0001", Type: "uint8", Quality: test.quality},
				},
			})
			if test.wantErr {
				if err == nil {
					t.Fatalf("extra attribute quality %q was accepted, want an error", test.quality)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if len(cluster.Attributes) != 1 {
				t.Fatalf("attributes = %d, want 1", len(cluster.Attributes))
			}
			if got := cluster.Attributes[0].Quality; !got.Is(test.want) || got.Invalid {
				t.Fatalf("quality = %+v, want %q", got, matter.NewQualityValue(test.want).String())
			}
		})
	}
}
