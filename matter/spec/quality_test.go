package spec

import (
	"testing"

	"github.com/project-chip/alchemy/asciidoc"
	"github.com/project-chip/alchemy/asciidoc/parse"
	"github.com/project-chip/alchemy/matter"
	"github.com/project-chip/alchemy/matter/types"
)

func readSyntheticTable(t *testing.T, input string) (*asciidoc.Document, *TableInfo) {
	t.Helper()
	document, err := parse.String(asciidoc.Path{}, input)
	if err != nil {
		t.Fatal(err)
	}
	var table *asciidoc.Table
	parse.SkimFunc(asciidoc.RawReader, document, document.Children(), func(found *asciidoc.Table) bool {
		table = found
		return true
	})
	if table == nil {
		t.Fatal("synthetic table missing")
	}
	info, err := ReadTable(document, asciidoc.RawReader, table)
	if err != nil {
		t.Fatal(err)
	}
	if len(info.Rows) != 2 {
		t.Fatalf("rows = %d, want 2", len(info.Rows))
	}
	return document, info
}

func TestReadQuality(t *testing.T) {
	for _, test := range []struct {
		name    string
		cell    string
		want    matter.Quality
		wantErr bool
	}{
		{"blank", "", matter.QualityNone, false},
		{"single", "X", matter.QualityNullable, false},
		{"space separated", "F X", matter.QualityFixed | matter.QualityNullable, false},
		{"word", "None", matter.QualityNone, true},
		{"dash", "-", matter.QualityNone, true},
		{"comma separated", "N, X", matter.QualityNone, true},
		{"lowercase letter", "x", matter.QualityNone, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			_, info := readSyntheticTable(t, "|===\n|ID |Name |Type |Quality |Conformance\n|0x0000 |SyntheticAttribute |uint8 |"+test.cell+" |M\n|===\n")
			got, err := info.ReadQuality(asciidoc.RawReader, info.Rows[1], types.EntityTypeAttribute, matter.TableColumnQuality)
			if test.wantErr {
				if err == nil {
					t.Fatalf("quality %q parsed as %q, want an error", test.cell, got.String())
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got != test.want {
				t.Fatalf("quality = %q, want %q", got.String(), test.want.String())
			}
		})
	}
}

func TestClusterRequirementQuality(t *testing.T) {
	for _, test := range []struct {
		name    string
		cell    string
		want    matter.Quality
		wantErr bool
	}{
		{"blank", "", matter.QualityNone, false},
		{"singleton", "I", matter.QualitySingleton, false},
		{"word", "None", matter.QualityNone, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			_, info := readSyntheticTable(t, "|===\n|ID |Cluster |Client/Server |Quality |Conformance\n|0x0006 |On/Off |Server |"+test.cell+" |M\n|===\n")
			library := &Library{Reader: asciidoc.RawReader}
			cr, err := library.toClusterRequirement(asciidoc.RawReader, nil, info, info.Rows[1])
			if test.wantErr {
				if err == nil {
					t.Fatalf("quality %q parsed as %q, want an error", test.cell, cr.Quality.String())
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if cr.Quality != test.want {
				t.Fatalf("quality = %q, want %q", cr.Quality.String(), test.want.String())
			}
		})
	}
}
