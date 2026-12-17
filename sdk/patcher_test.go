package sdk

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/project-chip/alchemy/internal/pipeline"
	"github.com/project-chip/alchemy/matter"
	"github.com/project-chip/alchemy/matter/spec"
)

func writeSpecFiles(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for name, contents := range files {
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(contents), 0600); err != nil {
			t.Fatal(err)
		}
	}
}

func clusterDoc(name string, id string, extra string) string {
	return "= " + name + " Cluster\n\n" +
		"== Classification\n\n" +
		"[options=\"header\",valign=\"middle\"]\n" +
		"|===\n" +
		"| Hierarchy | Role        | Scope    | PICS Code\n" +
		"| Base      | Application | Endpoint | X\n" +
		"|===\n\n" +
		"== Cluster ID\n\n" +
		"[options=\"header\",valign=\"middle\"]\n" +
		"|===\n" +
		"| ID | Name\n" +
		"| " + id + " | " + name + "\n" +
		"|===\n\n" +
		extra
}

func deviceTypeDoc(name string, id string, extra string) string {
	return "= " + name + " Device Type\n\n" +
		"== Classification\n\n" +
		"[options=\"header\",valign=\"middle\"]\n" +
		"|===\n" +
		"| Device Type ID | Device Type Name | Class  | Scope\n" +
		"| " + id + " | " + name + " | Simple | Endpoint\n" +
		"|===\n\n" +
		extra
}

func TestFeatureOverrideNameResolvesDeviceTypeRequirement(t *testing.T) {
	root := t.TempDir()
	writeSpecFiles(t, root, map[string]string{
		".github/alchemy/config.yaml": "libraries:\n" +
			"  - name: Main\n" +
			"    root-document: src/main.adoc\n",
		"src/main.adoc": "= Main\n\n:leveloffset: +1\n\n" +
			"include::app_clusters/ColorControl.adoc[]\n\n" +
			"include::service_device_management/BasicInformationCluster.adoc[]\n\n" +
			"include::service_device_management/BridgedDeviceBasicInformationCluster.adoc[]\n\n" +
			"include::device_types/BaseDeviceType.adoc[]\n\n" +
			"include::device_types/RootNode.adoc[]\n\n" +
			"include::device_types/ExtendedColorLight.adoc[]\n",
		"src/app_clusters/ColorControl.adoc": clusterDoc("Color Control", "0x0300",
			"== Features\n\n"+
				"[options=\"header\",valign=\"middle\"]\n"+
				"|===\n"+
				"| Bit | Code | Feature          | Conformance | Summary\n"+
				"| 0  s| HS   | HueSaturation    | O           | Supports color specification via hue/saturation.\n"+
				"|===\n"),
		"src/service_device_management/BasicInformationCluster.adoc":              clusterDoc("Basic Information", "0x0028", ""),
		"src/service_device_management/BridgedDeviceBasicInformationCluster.adoc": clusterDoc("Bridged Device Basic Information", "0x0039", ""),
		"src/device_types/BaseDeviceType.adoc": "= Base Device Type\n\n" +
			"== Cluster Requirements\n\n" +
			"[options=\"header\",valign=\"middle\"]\n" +
			"|===\n" +
			"| Cluster ID | Cluster Name      | Client/Server | Quality | Conformance\n" +
			"| 0x0028     | Basic Information | Server        |         | O\n" +
			"|===\n",
		"src/device_types/RootNode.adoc": deviceTypeDoc("Root Node", "0x0016", ""),
		"src/device_types/ExtendedColorLight.adoc": deviceTypeDoc("Extended Color Light", "0x010D",
			"== Cluster Requirements\n\n"+
				"[options=\"header\",valign=\"middle\"]\n"+
				"|===\n"+
				"| Cluster ID | Cluster Name  | Client/Server | Quality | Conformance\n"+
				"| 0x0300     | Color Control | Server        |         | M\n"+
				"|===\n\n"+
				"== Element Requirements\n\n"+
				"[options=\"header\",valign=\"middle\"]\n"+
				"|===\n"+
				"| Cluster ID | Cluster Name  | Element | Name             | Constraint | Access | Conformance\n"+
				"| 0x0300     | Color Control | Feature | HueSaturation    |            |        | O\n"+
				"|===\n"),
		".github/alchemy/errata.yaml": "errata:\n" +
			"  src/app_clusters/ColorControl.adoc:\n" +
			"    sdk:\n" +
			"      types:\n" +
			"        bitmaps:\n" +
			"          Features:\n" +
			"            fields:\n" +
			"              - name: HueSaturation\n" +
			"                override-name: Hue And Saturation\n",
	})

	s, _, err := spec.Parse(context.Background(), spec.ParserOptions{Root: root}, pipeline.ProcessingOptions{Serial: true, NoProgress: true}, []spec.BuilderOption{spec.Patch(NewPatcher())}, nil)
	if err != nil {
		t.Fatal(err)
	}

	colorControl := s.ClustersByName["Color Control"]
	if colorControl == nil {
		t.Fatal("Color Control cluster not parsed")
	}
	var hueSaturation *matter.Feature
	for _, b := range colorControl.Features.Bits {
		if f, ok := b.(*matter.Feature); ok && f.Code == "HS" {
			hueSaturation = f
		}
	}
	if hueSaturation == nil {
		t.Fatal("HS feature not parsed")
	}
	if hueSaturation.Name() != "Hue And Saturation" {
		t.Errorf("HS feature name = %q, want the errata's override-name", hueSaturation.Name())
	}

	deviceType := s.DeviceTypesByName["Extended Color Light"]
	if deviceType == nil {
		t.Fatal("Extended Color Light device type not parsed")
	}
	var requirement *matter.ElementRequirement
	for _, er := range deviceType.ElementRequirements {
		if er.ElementRef.Name == "HueSaturation" {
			requirement = er
		}
	}
	if requirement == nil {
		t.Fatal("HueSaturation element requirement not parsed")
	}
	// The device type names the feature as the spec does, so it has to be resolved before the override-name applies.
	if requirement.Entity != hueSaturation {
		t.Errorf("HueSaturation element requirement resolved to %v, want the HS feature", requirement.Entity)
	}
	for _, e := range s.Errors {
		if _, ok := e.(spec.ElementRequirementUnknownElementError); ok {
			t.Errorf("unexpected spec error: %v", e)
		}
	}
}
