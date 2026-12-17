package spec

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/project-chip/alchemy/config"
	"github.com/project-chip/alchemy/errata"
	"github.com/project-chip/alchemy/matter"
	"github.com/project-chip/alchemy/matter/types"
)

func TestTagFieldNamespace(t *testing.T) {
	for _, test := range []struct {
		name        string
		description string
	}{
		{"standard namespaces label", "This field SHALL be the ID of an area semantic tag, located within the <<ref_StandardNamespaces, Common Area Namespace>>."},
		{"namespace anchor", "This field SHALL be the ID of an area semantic tag, located within the <<ref_CommonAreaNamespace>>."},
	} {
		t.Run(test.name, func(t *testing.T) {
			root := t.TempDir()
			for name, contents := range map[string]string{
				"src/main.adoc": "= Main\n\ninclude::data_model/Data-Model.adoc[]\n",
				"src/data_model/Data-Model.adoc": "= Data Model\n\n" +
					"== Data Types\n\n" +
					"[[ref_LocationDescriptor, LocationDescriptorStruct]]\n" +
					"=== LocationDescriptorStruct Type\n\n" +
					"[options=\"header\",valign=\"middle\"]\n" +
					"|===\n" +
					"| ID | Name | Type | Constraint | Quality | Fallback | Access | Conformance\n" +
					"| 0 s| AreaType | tag | | X | | | M\n" +
					"|===\n\n" +
					"==== AreaType Field\n" + test.description + "\n",
				"src/standard_namespaces.adoc": "[[ref_StandardNamespaces, Standard Namespaces]]\n= Standard Namespaces\n\ninclude::namespaces/Namespace-Common-Area.adoc[]\n",
				"src/namespaces/Namespace-Common-Area.adoc": "[[ref_CommonAreaNamespace]]\n" +
					"= Common Area Semantic Tag Namespace\n\n" +
					"[options=\"header\",valign=\"middle\"]\n" +
					"|===\n" +
					"| ID   | Namespace\n" +
					"| 0x10 | Common Area Namespace\n" +
					"|===\n\n" +
					"[options=\"header\",valign=\"middle\"]\n" +
					"|===\n" +
					"| ID   | Name     | Summary\n" +
					"| 0x00 | Aisle    |\n" +
					"| 0x01 | Attic    |\n" +
					"|===\n",
			} {
				path := filepath.Join(root, name)
				if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, []byte(contents), 0600); err != nil {
					t.Fatal(err)
				}
			}

			errata := &errata.Collection{}
			cache := NewDocCache(root)
			var libraries []*Library
			for _, path := range []string{"src/main.adoc", "src/standard_namespaces.adoc"} {
				document, err := readFile(filepath.Join(root, path), root)
				if err != nil {
					t.Fatal(err)
				}
				library := NewLibrary(document, config.Library{Root: path}, errata, cache)
				if err := library.Preparse(root, nil); err != nil {
					t.Fatal(err)
				}
				libraries = append(libraries, library)
			}

			builder := NewBuilder(root, &config.Config{}, errata)
			// The fixture has no Basic Information cluster, so buildSpec returns an error, but only after it has read every entity.
			_, _ = builder.buildSpec(context.Background(), libraries)
			spec := builder.Spec

			var namespace *matter.Namespace
			for _, ns := range spec.Namespaces {
				if ns.Name == "Common Area" {
					namespace = ns
				}
			}
			if namespace == nil {
				t.Fatalf("Common Area namespace not parsed; namespaces = %v", spec.Namespaces)
			}

			var field *matter.Field
			for entity := range spec.GlobalObjects {
				if s, ok := entity.(*matter.Struct); ok && s.Name == "LocationDescriptorStruct" {
					for _, f := range s.Fields {
						if f.Name == "AreaType" {
							field = f
						}
					}
				}
			}
			if field == nil {
				t.Fatal("LocationDescriptorStruct.AreaType not parsed")
			}
			if field.Type == nil || field.Type.BaseType != types.BaseDataTypeTag {
				t.Fatalf("AreaType type = %v, want tag", field.Type)
			}

			builder.getTagNamespace(field)
			if field.Type.Entity != namespace {
				t.Errorf("AreaType namespace = %v (type name %q), want Common Area", field.Type.Entity, field.Type.Name)
			}
		})
	}
}
