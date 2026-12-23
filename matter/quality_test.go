package matter

import (
	"encoding/json"
	"testing"

	"github.com/project-chip/alchemy/matter/types"
)

func TestParseQuality(t *testing.T) {
	for _, test := range []struct {
		name        string
		input       string
		want        Quality
		wantInvalid bool
	}{
		{"blank", "", QualityNone, false},
		{"single", "X", QualityNullable, false},
		{"space separated", "F X", QualityFixed | QualityNullable, false},
		{"whitespace separated", "F\tX\nN", QualityFixed | QualityNullable | QualityNonVolatile, false},
		{"word None", "None", QualityNone, true},
		{"word Nullable", "Nullable", QualityNone, true},
		{"dash", "-", QualityNone, true},
		{"comma separated", "N, X", QualityNone, true},
		{"lowercase letter", "x", QualityNone, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			got := ParseQuality(test.input)
			if got.Invalid != test.wantInvalid {
				t.Fatalf("ParseQuality(%q).Invalid = %v, want %v", test.input, got.Invalid, test.wantInvalid)
			}
			if !got.Is(test.want) {
				t.Fatalf("ParseQuality(%q) quality = %q, want %q", test.input, got.String(), NewQualityValue(test.want).String())
			}
			if test.wantInvalid && got.Text != test.input {
				t.Fatalf("ParseQuality(%q).Text = %q, want %q", test.input, got.Text, test.input)
			}
		})
	}
}

func TestQualityValueMarshalJSON(t *testing.T) {
	q := NewQualityValue(QualityNullable | QualityFixed)
	got, err := json.Marshal(q)
	if err != nil {
		t.Fatalf("MarshalJSON error: %v", err)
	}
	want, err := json.Marshal(QualityNullable | QualityFixed)
	if err != nil {
		t.Fatalf("MarshalJSON reference error: %v", err)
	}
	if string(got) != string(want) {
		t.Fatalf("MarshalJSON = %s, want %s", got, want)
	}
}

func TestFieldInheritPreservesInvalidQuality(t *testing.T) {
	parent := NewField(nil, nil, types.EntityTypeAttribute)
	parent.Quality = NewQualityValue(QualityNullable)

	child := NewField(nil, nil, types.EntityTypeAttribute)
	child.Quality = ParseQuality("-")

	child.Inherit(parent)
	if !child.Quality.Invalid || child.Quality.Text != "-" {
		t.Fatalf("child.Quality = %+v, want invalid quality %q preserved", child.Quality, "-")
	}
}
