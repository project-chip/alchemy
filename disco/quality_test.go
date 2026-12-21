package disco

import (
	"context"
	"testing"

	"github.com/project-chip/alchemy/asciidoc"
	"github.com/project-chip/alchemy/asciidoc/parse"
	"github.com/project-chip/alchemy/config"
	"github.com/project-chip/alchemy/matter"
	"github.com/project-chip/alchemy/matter/spec"
)

func discoSyntheticTable(t *testing.T, input string) (*discoContext, *asciidoc.Section, *spec.TableInfo) {
	t.Helper()
	doc, err := parse.String(asciidoc.Path{}, input)
	if err != nil {
		t.Fatal(err)
	}
	section := parse.FindFirst[*asciidoc.Section](doc, asciidoc.RawReader, doc)
	if section == nil {
		t.Fatal("synthetic section missing")
	}
	var table *asciidoc.Table
	parse.SkimFunc(asciidoc.RawReader, section, section.Children(), func(found *asciidoc.Table) bool {
		table = found
		return true
	})
	if table == nil {
		t.Fatal("synthetic table missing")
	}
	info, err := spec.ReadTable(doc, asciidoc.RawReader, table)
	if err != nil {
		t.Fatal(err)
	}
	library := spec.NewLibrary(doc, config.Library{}, nil, nil)
	library.Reader = asciidoc.RawReader
	return &discoContext{Context: context.Background(), doc: doc, library: library}, section, info
}

func readCell(t *testing.T, info *spec.TableInfo, column matter.TableColumn) string {
	t.Helper()
	got, err := spec.RenderTableCell(asciidoc.RawReader, info.Rows[1].Cell(info.ColumnMap[column]))
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func TestFixQualityCells(t *testing.T) {
	for _, test := range []struct {
		name    string
		cell    string
		want    string
		wantErr bool
	}{
		{"reorders letters", "X F", "F X", false},
		{"word", "None", "None", true},
		{"dash", "-", "-", true},
	} {
		t.Run(test.name, func(t *testing.T) {
			cxt, section, info := discoSyntheticTable(t, "== Attributes\n\n|===\n|ID |Name |Type |Quality |Conformance\n|0x0000 |SyntheticAttribute |uint8 |"+test.cell+" |M\n|===\n")
			err := NewBaller(nil, DiscoOptions{FormatQuality: true}).fixQualityCells(cxt, &subSection{section: section, table: info})
			if test.wantErr && err == nil {
				t.Errorf("quality %q was accepted, want an error", test.cell)
			}
			if !test.wantErr && err != nil {
				t.Errorf("unexpected error: %v", err)
			}
			if got := readCell(t, info, matter.TableColumnQuality); got != test.want {
				t.Errorf("quality cell = %q, want %q", got, test.want)
			}
		})
	}
}

func TestFixConstraintCellsQuality(t *testing.T) {
	for _, test := range []struct {
		name    string
		quality string
		wantErr bool
	}{
		{"letters", "X", false},
		{"word", "Nullable", true},
	} {
		t.Run(test.name, func(t *testing.T) {
			cxt, section, info := discoSyntheticTable(t, "== Attributes\n\n|===\n|ID |Name |Type |Constraint |Quality |Conformance\n|0x0000 |SyntheticAttribute |int8 |-100 to 100 |"+test.quality+" |M\n|===\n")
			err := NewBaller(nil, DiscoOptions{}).fixConstraintCells(cxt, section, info)
			if test.wantErr && err == nil {
				t.Errorf("quality %q was accepted, want an error", test.quality)
			}
			if !test.wantErr && err != nil {
				t.Errorf("unexpected error: %v", err)
			}
		})
	}
}
