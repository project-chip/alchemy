package sdk

import (
	"context"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/project-chip/alchemy/internal/pipeline"
	"github.com/project-chip/alchemy/matter"
	"github.com/project-chip/alchemy/matter/constraint"
	"github.com/project-chip/alchemy/matter/spec"
	"github.com/project-chip/alchemy/provisional"
)

func clusterDoc(name string, id string, hierarchy string, extra string) string {
	return "= " + name + " Cluster\n\n" +
		"== Classification\n\n" +
		"[options=\"header\",valign=\"middle\"]\n" +
		"|===\n" +
		"| Hierarchy | Role        | Scope    | PICS Code\n" +
		"| " + hierarchy + " | Application | Endpoint | X\n" +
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

// parseTestSpec builds a spec with the SDK patcher from docs, plus the clusters and device types every build needs
func parseTestSpec(t *testing.T, docs map[string]string, errataYAML string, options ...ApplyErrataOption) *spec.Specification {
	t.Helper()
	files := map[string]string{
		"src/service_device_management/BasicInformationCluster.adoc":              clusterDoc("Basic Information", "0x0028", "Base", ""),
		"src/service_device_management/BridgedDeviceBasicInformationCluster.adoc": clusterDoc("Bridged Device Basic Information", "0x0039", "Base", ""),
		"src/device_types/BaseDeviceType.adoc": "= Base Device Type\n\n" +
			"== Cluster Requirements\n\n" +
			"[options=\"header\",valign=\"middle\"]\n" +
			"|===\n" +
			"| Cluster ID | Cluster Name      | Client/Server | Quality | Conformance\n" +
			"| 0x0028     | Basic Information | Server        |         | O\n" +
			"|===\n",
		"src/device_types/RootNode.adoc": deviceTypeDoc("Root Node", "0x0016", ""),
	}
	maps.Copy(files, docs)
	main := "= Main\n\n:leveloffset: +1\n\n"
	for _, name := range slices.Sorted(maps.Keys(files)) {
		main += "include::" + strings.TrimPrefix(name, "src/") + "[]\n\n"
	}
	files["src/main.adoc"] = main
	files[".github/alchemy/config.yaml"] = "libraries:\n" +
		"  - name: Main\n" +
		"    root-document: src/main.adoc\n"
	files[".github/alchemy/errata.yaml"] = errataYAML

	root := t.TempDir()
	for name, contents := range files {
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(contents), 0600); err != nil {
			t.Fatal(err)
		}
	}
	s, _, err := spec.Parse(context.Background(), spec.ParserOptions{Root: root}, pipeline.ProcessingOptions{Serial: true, NoProgress: true}, []spec.BuilderOption{spec.Patch(NewPatcher(options...))}, nil)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

const testBitmapDoc = "== Data Types\n\n" +
	"[[ref_TestBitmap, TestBitmap]]\n" +
	"=== TestBitmap Type\n\n" +
	"This data type is derived from map8.\n\n" +
	"[options=\"header\",valign=\"middle\"]\n" +
	"|===\n" +
	"| Bit | Name      | Summary     | Conformance\n" +
	"| 0  s| FirstBit  | First bit.  | M\n" +
	"| 1  s| SecondBit | Second bit. | M\n" +
	"|===\n\n"

func testBitmapNames(t *testing.T, s *spec.Specification, clusterName string) []string {
	t.Helper()
	cluster := s.ClustersByName[clusterName]
	if cluster == nil {
		t.Fatalf("%s cluster not parsed", clusterName)
	}
	for _, bm := range cluster.Bitmaps {
		if bm.Name == "TestBitmap" {
			var names []string
			for _, b := range bm.Bits {
				names = append(names, b.Name())
			}
			return names
		}
	}
	t.Fatalf("%s has no TestBitmap", clusterName)
	return nil
}

func TestFeatureOverrideNameResolvesDeviceTypeRequirement(t *testing.T) {
	s := parseTestSpec(t, map[string]string{
		"src/app_clusters/ColorControl.adoc": clusterDoc("Color Control", "0x0300", "Base",
			"== Features\n\n"+
				"[options=\"header\",valign=\"middle\"]\n"+
				"|===\n"+
				"| Bit | Code | Feature          | Conformance | Summary\n"+
				"| 0  s| HS   | HueSaturation    | O           | Supports color specification via hue/saturation.\n"+
				"|===\n"),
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
	},
		"errata:\n"+
			"  src/app_clusters/ColorControl.adoc:\n"+
			"    sdk:\n"+
			"      types:\n"+
			"        bitmaps:\n"+
			"          Features:\n"+
			"            fields:\n"+
			"              - name: HueSaturation\n"+
			"                override-name: Hue And Saturation\n")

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
	if len(s.Errors) != 0 {
		t.Fatalf("unexpected spec errors: %v", s.Errors)
	}
}

func TestBitOverrideNameAppliesToInheritedBitmapCopy(t *testing.T) {
	s := parseTestSpec(t, map[string]string{
		"src/service_device_management/BasicInformationCluster.adoc":              clusterDoc("Basic Information", "0x0028", "Base", testBitmapDoc),
		"src/service_device_management/BridgedDeviceBasicInformationCluster.adoc": clusterDoc("Bridged Device Basic Information", "0x0039", "Basic Information", ""),
	},
		"errata:\n"+
			"  src/service_device_management/BridgedDeviceBasicInformationCluster.adoc:\n"+
			"    sdk:\n"+
			"      types:\n"+
			"        bitmaps:\n"+
			"          TestBitmap:\n"+
			"            fields:\n"+
			"              - name: FirstBit\n"+
			"                override-name: First Bit Renamed\n")

	// The builder replaces the bridged cluster's bits with copies during data model resolution, between the patcher's hooks.
	if names := testBitmapNames(t, s, "Bridged Device Basic Information"); !slices.Equal(names, []string{"First Bit Renamed", "SecondBit"}) {
		t.Errorf("Bridged Device Basic Information TestBitmap bits = %q, want bit 0 renamed by its errata", names)
	}
	if names := testBitmapNames(t, s, "Basic Information"); !slices.Equal(names, []string{"FirstBit", "SecondBit"}) {
		t.Errorf("Basic Information TestBitmap bits = %q, want the spec names", names)
	}
}

func TestBitOverrideNameAppliesToClusterBitmap(t *testing.T) {
	s := parseTestSpec(t, map[string]string{
		"src/app_clusters/TestCluster.adoc": clusterDoc("Test", "0x0401", "Base", testBitmapDoc),
	},
		"errata:\n"+
			"  src/app_clusters/TestCluster.adoc:\n"+
			"    sdk:\n"+
			"      types:\n"+
			"        bitmaps:\n"+
			"          TestBitmap:\n"+
			"            fields:\n"+
			"              - name: SecondBit\n"+
			"                override-name: Second Bit Renamed\n")

	if names := testBitmapNames(t, s, "Test"); !slices.Equal(names, []string{"FirstBit", "Second Bit Renamed"}) {
		t.Errorf("Test TestBitmap bits = %q, want bit 1 renamed by the errata", names)
	}
}

func TestBitOverrideNameOnForceLocalBitmapCopy(t *testing.T) {
	s := parseTestSpec(t, map[string]string{
		"src/app_clusters/OwnerCluster.adoc": clusterDoc("Owner", "0x0401", "Base", testBitmapDoc),
		"src/app_clusters/UserCluster.adoc": clusterDoc("User", "0x0402", "Base",
			"== Attributes\n\n"+
				"[options=\"header\",valign=\"middle\"]\n"+
				"|===\n"+
				"| ID     | Name          | Type               | Constraint | Quality | Default | Access | Conformance\n"+
				"| 0x0000 | TestAttribute | <<ref_TestBitmap>> | all        |         | 0       | R V    | M\n"+
				"|===\n"),
	},
		"errata:\n"+
			"  src/app_clusters/OwnerCluster.adoc:\n"+
			"    sdk:\n"+
			"      types:\n"+
			"        bitmaps:\n"+
			"          TestBitmap:\n"+
			"            fields:\n"+
			"              - name: FirstBit\n"+
			"                override-name: Owner First\n"+
			"  src/app_clusters/UserCluster.adoc:\n"+
			"    sdk:\n"+
			"      types:\n"+
			"        bitmaps:\n"+
			"          TestBitmap:\n"+
			"            force-local: true\n"+
			"            fields:\n"+
			"              - name: SecondBit\n"+
			"                override-name: User Second\n")

	if names := testBitmapNames(t, s, "Owner"); !slices.Equal(names, []string{"Owner First", "SecondBit"}) {
		t.Errorf("Owner TestBitmap bits = %q, want bit 0 renamed by the owner's errata", names)
	}
	// The copy is made once the owner's renames apply, as copies of structs and enums are, and then takes the user's errata.
	if names := testBitmapNames(t, s, "User"); !slices.Equal(names, []string{"Owner First", "User Second"}) {
		t.Errorf("User TestBitmap bits = %q, want bit 0 renamed by the owner's errata and bit 1 by the user's", names)
	}
}

func TestBitOverrideNameOnSharedBitmapWhenSkippingSharedEntities(t *testing.T) {
	s := parseTestSpec(t, map[string]string{
		"src/app_clusters/TestBaseCluster.adoc":    clusterDoc("Test Base", "0x0401", "Base", testBitmapDoc),
		"src/app_clusters/TestDerivedCluster.adoc": clusterDoc("Test Derived", "0x0402", "Test Base", ""),
	},
		"errata:\n"+
			"  src/app_clusters/TestBaseCluster.adoc:\n"+
			"    sdk:\n"+
			"      types:\n"+
			"        bitmaps:\n"+
			"          TestBitmap:\n"+
			"            fields:\n"+
			"              - name: FirstBit\n"+
			"                override-name: Base First\n"+
			"                conformance: O\n"+
			"              - name: SecondBit\n"+
			"                override-name: Base Second\n"+
			"  src/app_clusters/TestDerivedCluster.adoc:\n"+
			"    sdk:\n"+
			"      shared-bitmaps:\n"+
			"        - TestBitmap\n"+
			"      types:\n"+
			"        bitmaps:\n"+
			"          TestBitmap:\n"+
			"            fields:\n"+
			"              - name: FirstBit\n"+
			"                override-name: Derived First\n",
		WithSkipSharedEntities(true))

	// The derived cluster's errata applies to its copy before the base cluster's does, and the base's entry for a bit the derived cluster renamed doesn't match it.
	if names := testBitmapNames(t, s, "Test Derived"); !slices.Equal(names, []string{"Derived First", "Base Second"}) {
		t.Errorf("Test Derived TestBitmap bits = %q, want bit 0 renamed by its own errata and bit 1 by the base's", names)
	}
	for _, bm := range s.ClustersByName["Test Derived"].Bitmaps {
		if bm.Name == "TestBitmap" {
			if c := bm.Bits[0].Conformance().ASCIIDocString(); c != "M" {
				t.Errorf("Test Derived TestBitmap bit 0 conformance = %q, want the spec's M", c)
			}
		}
	}
}

func TestBitOverrideNameErrorsWhenBitmapLosesTheBit(t *testing.T) {
	bitmap := matter.NewBitmap(nil, nil)
	bitmap.Name = "TestBitmap"
	bitmap.AddBit(matter.NewBitmapBit(nil, bitmap, "1", "SecondBit", "", nil))
	patcher := NewPatcher()
	patcher.bitRenames = map[bitRef]string{{bitmap: bitmap, bit: "0"}: "First Bit Renamed"}

	if err := patcher.AfterDataModelResolution(&spec.Specification{}); err == nil {
		t.Error("AfterDataModelResolution succeeded, want an error for the missing bit")
	}
}

func TestResolveAtomicOperationsBindsAtomicResponse(t *testing.T) {
	s := parseTestSpec(t, map[string]string{
		"src/data_model/Data-Model.adoc": "= Data Model\n\n" +
			"== Global Elements\n\n" +
			".Global Commands\n" +
			"[options=\"header\",valign=\"middle\"]\n" +
			"|===\n" +
			"| ID    | Name           | Direction        | Response       | Access | Conformance\n" +
			"| 0xFE s| AtomicRequest  | client => server | AtomicResponse | O      | desc\n" +
			"| 0xFD s| AtomicResponse | client <= server | N              |        | AtomicRequest\n" +
			"|===\n",
		"src/app_clusters/AtomicCluster.adoc": clusterDoc("Atomic Test", "0x0405", "Base",
			"== Attributes\n\n"+
				"[options=\"header\",valign=\"middle\"]\n"+
				"|===\n"+
				"| ID     | Name         | Type  | Constraint | Quality | Default | Access | Conformance\n"+
				"| 0x0000 | AtomicValue  | uint8 | all        | T       | 0       | RW VO  | M\n"+
				"|===\n"),
	}, "")

	cluster := s.ClustersByName["Atomic Test"]
	if cluster == nil {
		t.Fatal("Atomic Test cluster not parsed")
	}
	var atomicReq, atomicResp *matter.Command
	for _, cmd := range cluster.Commands {
		switch cmd.Name {
		case "AtomicRequest":
			atomicReq = cmd
		case "AtomicResponse":
			atomicResp = cmd
		}
	}
	if atomicReq == nil || atomicResp == nil {
		t.Fatalf("expected AtomicRequest and AtomicResponse commands on cluster, got req=%v resp=%v", atomicReq, atomicResp)
	}
	if atomicReq.Response == nil || atomicReq.Response.Entity != atomicResp {
		t.Fatalf("AtomicRequest.Response.Entity = %v, want %v", atomicReq.Response, atomicResp)
	}
}

func TestForceGlobalRedirectsWhenGlobalAlreadyExists(t *testing.T) {
	s := parseTestSpec(t, map[string]string{
		"src/data_model/Data-Model.adoc": "= Data Model\n\n" +
			"== Data Types\n\n" +
			"[[ref_MeasurementTypeEnum, MeasurementTypeEnum]]\n" +
			"=== MeasurementTypeEnum Type\n\n" +
			"This data type is derived from enum16.\n\n" +
			"[options=\"header\",valign=\"middle\"]\n" +
			"|===\n" +
			"| Value | Name         | Summary | Conformance\n" +
			"| 0    s| Unspecified  |         | M\n" +
			"| 17   s| SoilMoisture |         | M\n" +
			"|===\n",
		"src/app_clusters/EnergyCluster.adoc": clusterDoc("Energy Test", "0x0406", "Base",
			"== Data Types\n\n"+
				"[[ref_LocalMeasurementTypeEnum, MeasurementTypeEnum]]\n"+
				"=== MeasurementTypeEnum Type\n\n"+
				"This data type is derived from enum16.\n\n"+
				"[options=\"header\",valign=\"middle\"]\n"+
				"|===\n"+
				"| Value | Name        | Summary | Conformance\n"+
				"| 0    s| Unspecified |         | M\n"+
				"|===\n\n"+
				"== Attributes\n\n"+
				"[options=\"header\",valign=\"middle\"]\n"+
				"|===\n"+
				"| ID     | Name     | Type                              | Constraint | Quality | Default | Access | Conformance\n"+
				"| 0x0000 | MeasType | <<ref_LocalMeasurementTypeEnum>>  | all        |         | 0       | R V    | M\n"+
				"|===\n"),
	},
		"errata:\n"+
			"  src/app_clusters/EnergyCluster.adoc:\n"+
			"    sdk:\n"+
			"      types:\n"+
			"        enums:\n"+
			"          MeasurementTypeEnum:\n"+
			"            force-global: true\n")

	cluster := s.ClustersByName["Energy Test"]
	if cluster == nil {
		t.Fatal("Energy Test cluster not parsed")
	}
	for _, en := range cluster.Enums {
		if en.Name == "MeasurementTypeEnum" {
			t.Fatalf("expected MeasurementTypeEnum removed from cluster.Enums when force-global: true, still present")
		}
	}
	var measAttr *matter.Field
	for _, a := range cluster.Attributes {
		if a.Name == "MeasType" {
			measAttr = a
			break
		}
	}
	if measAttr == nil || measAttr.Type == nil {
		t.Fatal("MeasType attribute not found")
	}
	if _, isGlobal := s.GlobalObjects[measAttr.Type.Entity]; !isGlobal {
		t.Fatalf("MeasType.Type.Entity (%v) is not in spec.GlobalObjects", measAttr.Type.Entity)
	}
	globalEnum, ok := measAttr.Type.Entity.(*matter.Enum)
	if !ok {
		t.Fatalf("MeasType.Type.Entity type = %T, want *matter.Enum", measAttr.Type.Entity)
	}
	if len(globalEnum.Values) != 2 {
		t.Fatalf("expected redirected global MeasurementTypeEnum with 2 values, got %d", len(globalEnum.Values))
	}
}

func TestForceGlobalDataTypeRefsUsesFieldReferrer(t *testing.T) {
	s := parseTestSpec(t, map[string]string{
		"src/data_model/Data-Model.adoc": "= Data Model\n\n" +
			"== Data Types\n\n" +
			"[[ref_MeasurementTypeEnum, MeasurementTypeEnum]]\n" +
			"=== MeasurementTypeEnum Type\n\n" +
			"This data type is derived from enum16.\n\n" +
			"[options=\"header\",valign=\"middle\"]\n" +
			"|===\n" +
			"| Value | Name         | Summary | Conformance\n" +
			"| 0    s| Unspecified  |         | M\n" +
			"| 17   s| SoilMoisture |         | M\n" +
			"|===\n",
		"src/app_clusters/EnergyCluster.adoc": clusterDoc("Energy Test", "0x0406", "Base",
			"== Data Types\n\n"+
				"[[ref_LocalMeasurementTypeEnum, MeasurementTypeEnum]]\n"+
				"=== MeasurementTypeEnum Type\n\n"+
				"This data type is derived from enum16.\n\n"+
				"[options=\"header\",valign=\"middle\"]\n"+
				"|===\n"+
				"| Value | Name        | Summary | Conformance\n"+
				"| 0    s| Unspecified |         | M\n"+
				"|===\n\n"+
				"== Attributes\n\n"+
				"[options=\"header\",valign=\"middle\"]\n"+
				"|===\n"+
				"| ID     | Name     | Type                              | Constraint | Quality | Default | Access | Conformance\n"+
				"| 0x0000 | MeasType | <<ref_LocalMeasurementTypeEnum>>  | all        |         | 0       | R V    | P, M\n"+
				"|===\n"),
	},
		"errata:\n"+
			"  src/app_clusters/EnergyCluster.adoc:\n"+
			"    sdk:\n"+
			"      types:\n"+
			"        enums:\n"+
			"          MeasurementTypeEnum:\n"+
			"            force-global: true\n")

	cluster := s.ClustersByName["Energy Test"]
	if cluster == nil {
		t.Fatal("Energy Test cluster not parsed")
	}
	var measAttr *matter.Field
	for _, a := range cluster.Attributes {
		if a.Name == "MeasType" {
			measAttr = a
			break
		}
	}
	if measAttr == nil || measAttr.Type == nil {
		t.Fatal("MeasType attribute not found")
	}
	globalEnum := measAttr.Type.Entity
	refs, ok := s.DataTypeRefs.Get(globalEnum)
	if !ok {
		t.Fatalf("expected DataTypeRefs entry for global enum %v", globalEnum)
	}
	if _, hasField := refs.Load(measAttr); !hasField {
		t.Errorf("expected DataTypeRefs for %v to include field referrer %v", globalEnum, measAttr)
	}
	if _, hasCluster := refs.Load(cluster); hasCluster {
		t.Errorf("DataTypeRefs for %v unexpectedly includes cluster referrer %v", globalEnum, cluster)
	}
	if state := provisional.Check(s, globalEnum, globalEnum); state != provisional.StateAllDataTypeReferencesProvisional {
		t.Errorf("provisional.Check(globalEnum) = %s, want %s", state, provisional.StateAllDataTypeReferencesProvisional)
	}
}

func TestForceGlobalRemapsConstraintAndFallbackRefs(t *testing.T) {
	s := parseTestSpec(t, map[string]string{
		"src/data_model/Data-Model.adoc": "= Data Model\n\n" +
			"== Data Types\n\n" +
			"[[ref_MeasurementTypeEnum, MeasurementTypeEnum]]\n" +
			"=== MeasurementTypeEnum Type\n\n" +
			"This data type is derived from enum16.\n\n" +
			"[options=\"header\",valign=\"middle\"]\n" +
			"|===\n" +
			"| Value | Name         | Summary | Conformance\n" +
			"| 0    s| Unspecified  |         | M\n" +
			"| 17   s| SoilMoisture |         | M\n" +
			"|===\n\n" +
			"[[ref_MeasurementStruct, MeasurementStruct]]\n" +
			"=== MeasurementStruct Type\n\n" +
			"[options=\"header\",valign=\"middle\"]\n" +
			"|===\n" +
			"| ID | Name  | Type   | Constraint | Quality | Default | Access | Conformance\n" +
			"| 0  | Value | uint16 | all        |         | 0       |        | M\n" +
			"|===\n",
		"src/app_clusters/EnergyCluster.adoc": clusterDoc("Energy Test", "0x0406", "Base",
			"== Data Types\n\n"+
				"[[ref_LocalMeasurementTypeEnum, MeasurementTypeEnum]]\n"+
				"=== MeasurementTypeEnum Type\n\n"+
				"This data type is derived from enum16.\n\n"+
				"[options=\"header\",valign=\"middle\"]\n"+
				"|===\n"+
				"| Value | Name        | Summary | Conformance\n"+
				"| 0    s| Unspecified |         | M\n"+
				"|===\n\n"+
				"[[ref_LocalMeasurementStruct, MeasurementStruct]]\n"+
				"=== MeasurementStruct Type\n\n"+
				"[options=\"header\",valign=\"middle\"]\n"+
				"|===\n"+
				"| ID | Name  | Type   | Constraint | Quality | Default | Access | Conformance\n"+
				"| 0  | Value | uint16 | all        |         | 0       |        | M\n"+
				"|===\n\n"+
				"== Attributes\n\n"+
				"[options=\"header\",valign=\"middle\"]\n"+
				"|===\n"+
				"| ID     | Name                  | Type                              | Constraint                                    | Quality | Default      | Access | Conformance\n"+
				"| 0x0000 | MeasType              | <<ref_LocalMeasurementTypeEnum>>  | min Unspecified                               |         | SoilMoisture | R V    | M\n"+
				"| 0x0001 | FallbackLocalEnum     | <<ref_LocalMeasurementTypeEnum>>  | all                                           |         | Unspecified  | R V    | M\n"+
				"| 0x0002 | RefConstraint         | uint16                            | min <<ref_LocalMeasurementTypeEnum>>.Unspecified |      | 0            | R V    | M\n"+
				"| 0x0003 | StructAttr            | <<ref_LocalMeasurementStruct>>    | all                                           |         |              | R V    | M\n"+
				"| 0x0004 | StructFieldConstraint | uint16                            | max <<ref_LocalMeasurementStruct>>.Value      |         | 0            | R V    | M\n"+
				"|===\n"),
	},
		"errata:\n"+
			"  src/app_clusters/EnergyCluster.adoc:\n"+
			"    sdk:\n"+
			"      types:\n"+
			"        enums:\n"+
			"          MeasurementTypeEnum:\n"+
			"            force-global: true\n"+
			"        structs:\n"+
			"          MeasurementStruct:\n"+
			"            force-global: true\n")

	if len(s.Errors) != 0 {
		t.Fatalf("unexpected spec errors: %v", s.Errors)
	}

	var globalEnum *matter.Enum
	var globalStruct *matter.Struct
	for entity := range s.GlobalObjects {
		switch e := entity.(type) {
		case *matter.Enum:
			if e.Name == "MeasurementTypeEnum" {
				globalEnum = e
			}
		case *matter.Struct:
			if e.Name == "MeasurementStruct" {
				globalStruct = e
			}
		}
	}
	if globalEnum == nil || globalStruct == nil {
		t.Fatalf("expected global enum and struct, got enum=%v struct=%v", globalEnum, globalStruct)
	}
	var globalUnspecified, globalSoilMoisture *matter.EnumValue
	for _, v := range globalEnum.Values {
		switch v.Name {
		case "Unspecified":
			globalUnspecified = v
		case "SoilMoisture":
			globalSoilMoisture = v
		}
	}
	var globalStructValue *matter.Field
	for _, f := range globalStruct.Fields {
		if f.Name == "Value" {
			globalStructValue = f
		}
	}
	if globalUnspecified == nil || globalSoilMoisture == nil || globalStructValue == nil {
		t.Fatalf("missing expected global members: Unspecified=%v SoilMoisture=%v Value=%v", globalUnspecified, globalSoilMoisture, globalStructValue)
	}

	cluster := s.ClustersByName["Energy Test"]
	if cluster == nil {
		t.Fatal("Energy Test cluster not parsed")
	}
	attrs := make(map[string]*matter.Field)
	for _, a := range cluster.Attributes {
		attrs[a.Name] = a
	}

	unwrapConstraint := func(c constraint.Constraint) constraint.Constraint {
		if set, ok := c.(constraint.Set); ok && len(set) == 1 {
			return set[0]
		}
		return c
	}

	// MeasType: constraint "min Unspecified" -> global Unspecified; fallback "SoilMoisture" -> global SoilMoisture.
	measType := attrs["MeasType"]
	if measType == nil {
		t.Fatal("MeasType attribute not found")
	}
	minCon, ok := unwrapConstraint(measType.Constraint).(*constraint.MinConstraint)
	if !ok {
		t.Fatalf("MeasType.Constraint type = %T, want *constraint.MinConstraint", measType.Constraint)
	}
	minID, ok := minCon.Minimum.(*constraint.IdentifierLimit)
	if !ok {
		t.Fatalf("MeasType.Constraint.Minimum type = %T, want *constraint.IdentifierLimit", minCon.Minimum)
	}
	if minID.Entity != globalUnspecified {
		t.Errorf("MeasType min constraint Entity = %v (parent %v), want global Unspecified %v", minID.Entity, minID.Entity.Parent(), globalUnspecified)
	}
	fbID, ok := measType.Fallback.(*constraint.IdentifierLimit)
	if !ok {
		t.Fatalf("MeasType.Fallback type = %T, want *constraint.IdentifierLimit", measType.Fallback)
	}
	if fbID.Entity != globalSoilMoisture {
		t.Errorf("MeasType fallback Entity = %v, want global SoilMoisture %v", fbID.Entity, globalSoilMoisture)
	}

	// FallbackLocalEnum: fallback "Unspecified" -> global Unspecified.
	fbLocal := attrs["FallbackLocalEnum"]
	if fbLocal == nil {
		t.Fatal("FallbackLocalEnum attribute not found")
	}
	fbLocalID, ok := fbLocal.Fallback.(*constraint.IdentifierLimit)
	if !ok {
		t.Fatalf("FallbackLocalEnum.Fallback type = %T, want *constraint.IdentifierLimit", fbLocal.Fallback)
	}
	if fbLocalID.Entity != globalUnspecified {
		t.Errorf("FallbackLocalEnum fallback Entity = %v (parent %v), want global Unspecified %v", fbLocalID.Entity, fbLocalID.Entity.Parent(), globalUnspecified)
	}

	// RefConstraint: "min <<ref_LocalMeasurementTypeEnum>>.Unspecified" -> global enum + global Unspecified.
	refCon := attrs["RefConstraint"]
	if refCon == nil {
		t.Fatal("RefConstraint attribute not found")
	}
	refMin, ok := unwrapConstraint(refCon.Constraint).(*constraint.MinConstraint)
	if !ok {
		t.Fatalf("RefConstraint.Constraint type = %T, want *constraint.MinConstraint", refCon.Constraint)
	}
	refLim, ok := refMin.Minimum.(*constraint.ReferenceLimit)
	if !ok {
		t.Fatalf("RefConstraint.Constraint.Minimum type = %T, want *constraint.ReferenceLimit", refMin.Minimum)
	}
	if refLim.Entity != globalEnum {
		t.Errorf("RefConstraint ref Entity = %v, want global MeasurementTypeEnum %v", refLim.Entity, globalEnum)
	}
	refField, ok := refLim.Field.(*constraint.IdentifierLimit)
	if !ok || refField.Entity != globalUnspecified {
		t.Errorf("RefConstraint ref Field = %v, want global Unspecified %v", refLim.Field, globalUnspecified)
	}

	// StructFieldConstraint: "max <<ref_LocalMeasurementStruct>>.Value" -> global struct + global Value field.
	structCon := attrs["StructFieldConstraint"]
	if structCon == nil {
		t.Fatal("StructFieldConstraint attribute not found")
	}
	structMax, ok := unwrapConstraint(structCon.Constraint).(*constraint.MaxConstraint)
	if !ok {
		t.Fatalf("StructFieldConstraint.Constraint type = %T, want *constraint.MaxConstraint", structCon.Constraint)
	}
	structRef, ok := structMax.Maximum.(*constraint.ReferenceLimit)
	if !ok {
		t.Fatalf("StructFieldConstraint.Constraint.Maximum type = %T, want *constraint.ReferenceLimit", structMax.Maximum)
	}
	if structRef.Entity != globalStruct {
		t.Errorf("StructFieldConstraint ref Entity = %v, want global MeasurementStruct %v", structRef.Entity, globalStruct)
	}
	structField, ok := structRef.Field.(*constraint.IdentifierLimit)
	if !ok || structField.Entity != globalStructValue {
		t.Errorf("StructFieldConstraint ref Field = %v, want global Value %v", structRef.Field, globalStructValue)
	}
}
