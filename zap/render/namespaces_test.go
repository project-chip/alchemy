package render

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/beevik/etree"
	"github.com/project-chip/alchemy/matter"
	"github.com/project-chip/alchemy/matter/spec"
)

func TestMatterNamespaceName(t *testing.T) {
	names := []string{"Common Closure", "Closure", "Common Area", "Common Location", "Common Relative Position", "Closure Panel"}
	specification := &spec.Specification{}
	for i, name := range names {
		specification.Namespaces = append(specification.Namespaces, &matter.Namespace{ID: matter.NewNumber(uint64(i)), Name: name})
	}

	want := []string{"CommonClosureTag", "ClosureTag", "AreaTypeTag", "LocationTag", "RelativePositionTag", "ClosurePanelTag"}
	for i, ns := range specification.Namespaces {
		if got := matterNamespaceName(specification, ns); got != want[i] {
			t.Errorf("matterNamespaceName(%q) = %q, want %q", ns.Name, got, want[i])
		}
	}
}

func TestRemoveEnumsReportsEnumsNoNamespaceGenerates(t *testing.T) {
	doc := etree.NewDocument()
	err := doc.ReadFromString(`<configurator><enum name="SemanticTagNamespaceID"/><enum name="ClosureTag"/><enum name="HandTypedTag"/><struct name="Kept"/></configurator>`)
	if err != nil {
		t.Fatal(err)
	}
	configurator := doc.SelectElement("configurator")

	unknown := removeEnums(configurator, map[string]*matter.Namespace{"ClosureTag": {}})

	if !slices.Equal(unknown, []string{"HandTypedTag"}) {
		t.Errorf("removeEnums reported %v, want [HandTypedTag]", unknown)
	}
	if n := len(configurator.SelectElements("enum")); n != 0 {
		t.Errorf("%d enums left after removeEnums, want 0", n)
	}
	if configurator.SelectElement("struct") == nil {
		t.Error("removeEnums removed a non-enum element")
	}
}

func TestNamespacePatcherGeneratesSDKNamespaceIDEnumName(t *testing.T) {
	sdkRoot := t.TempDir()
	xmlDir := filepath.Join(sdkRoot, "src/app/zap-templates/zcl/data-model/chip")
	if err := os.MkdirAll(xmlDir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(xmlDir, "semantic-tag-namespace-enums.xml"), []byte(`<configurator><enum name="SemanticTagNamespaceID" type="enum8"/></configurator>`), 0644); err != nil {
		t.Fatal(err)
	}
	specification := &spec.Specification{Namespaces: []*matter.Namespace{{ID: matter.NewNumber(7), Name: "Common Position"}}}

	outputs, err := NewNamespacePatcher(sdkRoot, specification).Process(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	doc := etree.NewDocument()
	if err := doc.ReadFromBytes(outputs[0].Content); err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range doc.SelectElement("configurator").SelectElements("enum") {
		names = append(names, e.SelectAttrValue("name", ""))
	}
	// The SDK's generated code refers to the namespace ID enum by this name.
	if want := []string{"SemanticTagNamespaceID", "PositionTag"}; !slices.Equal(names, want) {
		t.Errorf("generated enums %v, want %v", names, want)
	}
}
