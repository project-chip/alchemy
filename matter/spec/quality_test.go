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
		name        string
		cell        string
		want        matter.Quality
		wantInvalid bool
	}{
		{"blank", "", matter.QualityNone, false},
		{"single", "X", matter.QualityNullable, false},
		{"space separated", "F X", matter.QualityFixed | matter.QualityNullable, false},
		{"word", "None", matter.QualityNone, true},
		{"dash", "-", matter.QualityNone, true},
		{"comma separated", "N, X", matter.QualityNone, true},
		{"lowercase letter", "x", matter.QualityNone, true},
		{"disallowed for attribute", "I", matter.QualitySingleton, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			_, info := readSyntheticTable(t, "|===\n|ID |Name |Type |Quality |Conformance\n|0x0000 |SyntheticAttribute |uint8 |"+test.cell+" |M\n|===\n")
			got, err := info.ReadQuality(asciidoc.RawReader, info.Rows[1], types.EntityTypeAttribute, matter.TableColumnQuality)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got.Invalid != test.wantInvalid {
				t.Fatalf("quality %q Invalid = %v, want %v", test.cell, got.Invalid, test.wantInvalid)
			}
			if !got.Is(test.want) {
				t.Fatalf("quality = %q, want %q", got.String(), matter.NewQualityValue(test.want).String())
			}
			if test.wantInvalid && got.Text != test.cell {
				t.Fatalf("quality %q Text = %q, want %q", test.cell, got.Text, test.cell)
			}
		})
	}
}

func TestClusterRequirementQuality(t *testing.T) {
	for _, test := range []struct {
		name        string
		cell        string
		want        matter.Quality
		wantInvalid bool
	}{
		{"blank", "", matter.QualityNone, false},
		{"singleton", "I", matter.QualitySingleton, false},
		{"word", "None", matter.QualityNone, true},
		{"disallowed for cluster", "X", matter.QualityNullable, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			_, info := readSyntheticTable(t, "|===\n|ID |Cluster |Client/Server |Quality |Conformance\n|0x0006 |On/Off |Server |"+test.cell+" |M\n|===\n")
			library := &Library{Reader: asciidoc.RawReader}
			cr, err := library.toClusterRequirement(asciidoc.RawReader, nil, info, info.Rows[1])
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if cr.Quality.Invalid != test.wantInvalid {
				t.Fatalf("quality %q Invalid = %v, want %v", test.cell, cr.Quality.Invalid, test.wantInvalid)
			}
			if !cr.Quality.Is(test.want) {
				t.Fatalf("quality = %q, want %q", cr.Quality.String(), matter.NewQualityValue(test.want).String())
			}
		})
	}
}

func TestValidateNonFieldQualities(t *testing.T) {
	cluster := matter.NewCluster(nil)
	cluster.Name = "SyntheticCluster"
	cluster.Quality = matter.ParseQuality("None")

	cmd := matter.NewCommand(nil, cluster)
	cmd.ID = matter.NewNumber(0)
	cmd.Name = "SyntheticCommand"
	cmd.Direction = matter.InterfaceServer
	cmd.Quality = matter.ParseQuality("BadCmd")
	cluster.Commands = append(cluster.Commands, cmd)

	dt := matter.NewDeviceType(nil)
	dt.ID = matter.NewNumber(1)
	dt.Name = "SyntheticDevice"

	cr := matter.NewClusterRequirement(dt, nil)
	cr.Quality = matter.ParseQuality("BadCR")
	dt.ClusterRequirements = append(dt.ClusterRequirements, cr)

	er := matter.NewElementRequirement(dt, nil)
	er.Quality = matter.ParseQuality("BadER")
	dt.ElementRequirements = append(dt.ElementRequirements, &er)

	composedCR := matter.NewClusterRequirement(dt, nil)
	composedCR.Quality = matter.ParseQuality("BadComposedCR")
	dt.ComposedDeviceTypeClusterRequirements = append(dt.ComposedDeviceTypeClusterRequirements, matter.NewDeviceTypeClusterRequirement(dt, composedCR, nil))

	composedER := matter.NewElementRequirement(dt, nil)
	composedER.Quality = matter.ParseQuality("BadComposedER")
	dt.ComposedDeviceTypeElementRequirements = append(dt.ComposedDeviceTypeElementRequirements, matter.NewDeviceTypeElementRequirement(dt, &composedER, nil))

	s := &Specification{
		BaseDeviceType: matter.NewDeviceType(nil),
		Clusters:       map[*matter.Cluster]struct{}{cluster: {}},
		DeviceTypes:    []*matter.DeviceType{dt},
	}

	Validate(s)

	got := make(map[string]bool)
	for _, err := range s.Errors {
		if iqe, ok := err.(*InvalidQualityError); ok {
			got[iqe.Quality] = true
		}
	}
	for _, want := range []string{"None", "BadCmd", "BadCR", "BadER", "BadComposedCR", "BadComposedER"} {
		if !got[want] {
			t.Errorf("missing InvalidQualityError for %q; got %v", want, got)
		}
	}
}
