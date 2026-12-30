package render

import (
	"context"
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/beevik/etree"
	"github.com/project-chip/alchemy/errata"
	"github.com/project-chip/alchemy/internal/pipeline"
	"github.com/project-chip/alchemy/matter"
	"github.com/project-chip/alchemy/matter/spec"
	"github.com/project-chip/alchemy/zap"
)

func testClusterDoc(name string, id string) string {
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
		"|===\n"
}

func testDeviceTypeDoc(name string, id string) string {
	return "= " + name + " Device Type\n\n" +
		"== Classification\n\n" +
		"[options=\"header\",valign=\"middle\"]\n" +
		"|===\n" +
		"| Device Type ID | Device Type Name | Class  | Scope\n" +
		"| " + id + " | " + name + " | Simple | Endpoint\n" +
		"|===\n"
}

func writeTestFiles(t *testing.T, root string, files map[string]string) {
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

func TestClusterListKeysMatchClusterDefines(t *testing.T) {
	docs := map[string]string{
		// Every spec needs these.
		"src/service_device_management/BasicInformationCluster.adoc":              testClusterDoc("Basic Information", "0x0028"),
		"src/service_device_management/BridgedDeviceBasicInformationCluster.adoc": testClusterDoc("Bridged Device Basic Information", "0x0039"),
		"src/device_types/BaseDeviceType.adoc": "= Base Device Type\n\n" +
			"== Cluster Requirements\n\n" +
			"[options=\"header\",valign=\"middle\"]\n" +
			"|===\n" +
			"| Cluster ID | Cluster Name      | Client/Server | Quality | Conformance\n" +
			"| 0x0028     | Basic Information | Server        |         | O\n" +
			"|===\n",
		"src/device_types/RootNode.adoc": testDeviceTypeDoc("Root Node", "0x0016"),

		"src/app_clusters/OvenCavityOperationalState.adoc": testClusterDoc("Oven Cavity Operational State", "0x0048"),
		"src/app_clusters/WebRTCTransportProvider.adoc":    testClusterDoc("WebRTC Transport Provider", "0x0553"),
		"src/app_clusters/AliasedKey.adoc":                 testClusterDoc("Aliased Key", "0xFFF1FC01"),
	}
	main := "= Main\n\n:leveloffset: +1\n\n"
	for _, name := range slices.Sorted(maps.Keys(docs)) {
		main += "include::" + strings.TrimPrefix(name, "src/") + "[]\n\n"
	}
	specFiles := maps.Clone(docs)
	specFiles["src/main.adoc"] = main
	specFiles[filepath.Join(".github", "alchemy", "config.yaml")] = "libraries:\n" +
		"  - name: Main\n" +
		"    root-document: src/main.adoc\n"
	specFiles[filepath.Join(".github", "alchemy", "errata.yaml")] = "errata:\n" +
		"  src/app_clusters/AliasedKey.adoc:\n" +
		"    sdk:\n" +
		"      cluster-list-keys:\n" +
		"        ALIASED_KEY_CLUSTER: RENAMED_KEY_CLUSTER\n"
	specRoot := t.TempDir()
	writeTestFiles(t, specRoot, specFiles)

	sdkRoot := t.TempDir()
	writeTestFiles(t, sdkRoot, map[string]string{
		"src/app/zap_cluster_list.json": `{
			"ClientDirectories": {},
			"ServerDirectories": {
				"BASIC_INFORMATION_CLUSTER": ["basic-information"],
				"BRIDGED_DEVICE_BASIC_INFORMATION_CLUSTER": ["bridged-device-basic-information-server"],
				"OPERATIONAL_STATE_OVEN_CLUSTER": ["operational-state-server"]
			}
		}`,
		"src/app/zap-templates/zcl/data-model/chip/oven-cavity-operational-state-cluster.xml": `<?xml version="1.0"?>
<configurator>
  <domain name="CHIP"/>
  <cluster>
    <domain>Appliances</domain>
    <name>Oven Cavity Operational State</name>
    <code>0x0048</code>
    <define>OPERATIONAL_STATE_OVEN_CLUSTER</define>
  </cluster>
</configurator>
`,
	})

	cxt := context.Background()
	options := pipeline.ProcessingOptions{Serial: true, NoProgress: true}
	specification, specDocs, err := spec.Parse(cxt, spec.ParserOptions{Root: specRoot}, options, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	clusters, _, _, err := SplitZAPDocs(cxt, specification, specDocs)
	if err != nil {
		t.Fatal(err)
	}
	generator := &TemplateGenerator{
		spec:           specification,
		sdkRoot:        sdkRoot,
		ClusterAliases: pipeline.NewConcurrentMap[string, []string](),
		ClusterDefines: pipeline.NewConcurrentMap[*matter.Cluster, string](),
	}
	if _, err = pipeline.Parallel(cxt, options, generator, clusters); err != nil {
		t.Fatal(err)
	}
	clusterList, err := pipeline.Collective(cxt, options, NewClusterListPatcher(specification, sdkRoot, generator.ClusterDefines), clusters)
	if err != nil {
		t.Fatal(err)
	}
	if clusterList.Size() != 1 {
		t.Fatalf("cluster list patcher wrote %d files, want 1", clusterList.Size())
	}
	var patched struct {
		ClientDirectories map[string][]string
		ServerDirectories map[string][]string
	}
	clusterList.Range(func(path string, data *pipeline.Data[[]byte]) bool {
		err = json.Unmarshal(data.Content, &patched)
		return false
	})
	if err != nil {
		t.Fatal(err)
	}

	// Each cluster is keyed by the define in its XML: the existing one for Oven Cavity Operational State,
	// and the generated one for WebRTC Transport Provider, which has no XML yet
	want := []string{
		"BASIC_INFORMATION_CLUSTER",
		"BRIDGED_DEVICE_BASIC_INFORMATION_CLUSTER",
		"OPERATIONAL_STATE_OVEN_CLUSTER",
		"RENAMED_KEY_CLUSTER",
		"WEB_RTC_TRANSPORT_PROVIDER_CLUSTER",
	}
	if got := slices.Sorted(maps.Keys(patched.ServerDirectories)); !slices.Equal(got, want) {
		t.Errorf("ServerDirectories keys = %v, want %v", got, want)
	}
	if got := slices.Sorted(maps.Keys(patched.ClientDirectories)); !slices.Equal(got, want) {
		t.Errorf("ClientDirectories keys = %v, want %v", got, want)
	}
}

func TestClusterListEmptyDefineAndNilMaps(t *testing.T) {
	docs := map[string]string{
		"src/service_device_management/BasicInformationCluster.adoc":              testClusterDoc("Basic Information", "0x0028"),
		"src/service_device_management/BridgedDeviceBasicInformationCluster.adoc": testClusterDoc("Bridged Device Basic Information", "0x0039"),
		"src/device_types/BaseDeviceType.adoc": "= Base Device Type\n\n" +
			"== Cluster Requirements\n\n" +
			"[options=\"header\",valign=\"middle\"]\n" +
			"|===\n" +
			"| Cluster ID | Cluster Name      | Client/Server | Quality | Conformance\n" +
			"| 0x0028     | Basic Information | Server        |         | O\n" +
			"|===\n",
		"src/device_types/RootNode.adoc":    testDeviceTypeDoc("Root Node", "0x0016"),
		"src/app_clusters/EmptyDefine.adoc": testClusterDoc("Empty Define", "0xFFF1FC02"),
	}
	main := "= Main\n\n:leveloffset: +1\n\n"
	for _, name := range slices.Sorted(maps.Keys(docs)) {
		main += "include::" + strings.TrimPrefix(name, "src/") + "[]\n\n"
	}
	specFiles := maps.Clone(docs)
	specFiles["src/main.adoc"] = main
	specFiles[filepath.Join(".github", "alchemy", "config.yaml")] = "libraries:\n" +
		"  - name: Main\n" +
		"    root-document: src/main.adoc\n"
	specRoot := t.TempDir()
	writeTestFiles(t, specRoot, specFiles)

	sdkRoot := t.TempDir()
	writeTestFiles(t, sdkRoot, map[string]string{
		"src/app/zap_cluster_list.json": `{
			"ClientDirectories": {},
			"ServerDirectories": {
				"BASIC_INFORMATION_CLUSTER": ["basic-information"],
				"BRIDGED_DEVICE_BASIC_INFORMATION_CLUSTER": ["bridged-device-basic-information-server"]
			}
		}`,
		"src/app/zap-templates/zcl/data-model/chip/empty-define-cluster.xml": `<?xml version="1.0"?>
<configurator>
  <domain name="CHIP"/>
  <cluster>
    <domain>General</domain>
    <name>Empty Define</name>
    <code>0xFFF1FC02</code>
    <define></define>
  </cluster>
</configurator>
`,
	})

	cxt := context.Background()
	options := pipeline.ProcessingOptions{Serial: true, NoProgress: true}
	specification, specDocs, err := spec.Parse(cxt, spec.ParserOptions{Root: specRoot}, options, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	clusters, _, _, err := SplitZAPDocs(cxt, specification, specDocs)
	if err != nil {
		t.Fatal(err)
	}

	t.Run("empty_define_falls_back_to_name", func(t *testing.T) {
		generator := &TemplateGenerator{
			spec:           specification,
			sdkRoot:        sdkRoot,
			ClusterAliases: pipeline.NewConcurrentMap[string, []string](),
			ClusterDefines: pipeline.NewConcurrentMap[*matter.Cluster, string](),
		}
		if _, err := pipeline.Parallel(cxt, options, generator, clusters); err != nil {
			t.Fatal(err)
		}
		clusterList, err := pipeline.Collective(cxt, options, NewClusterListPatcher(specification, sdkRoot, generator.ClusterDefines), clusters)
		if err != nil {
			t.Fatal(err)
		}
		var patched struct {
			ClientDirectories map[string][]string
			ServerDirectories map[string][]string
		}
		clusterList.Range(func(path string, data *pipeline.Data[[]byte]) bool {
			err = json.Unmarshal(data.Content, &patched)
			return false
		})
		if err != nil {
			t.Fatal(err)
		}
		want := []string{
			"BASIC_INFORMATION_CLUSTER",
			"BRIDGED_DEVICE_BASIC_INFORMATION_CLUSTER",
			"EMPTY_DEFINE_CLUSTER",
		}
		if got := slices.Sorted(maps.Keys(patched.ServerDirectories)); !slices.Equal(got, want) {
			t.Errorf("ServerDirectories keys = %v, want %v", got, want)
		}
		if got := slices.Sorted(maps.Keys(patched.ClientDirectories)); !slices.Equal(got, want) {
			t.Errorf("ClientDirectories keys = %v, want %v", got, want)
		}
	})

	t.Run("nil_cluster_defines_in_patcher", func(t *testing.T) {
		clusterList, err := pipeline.Collective(cxt, options, NewClusterListPatcher(specification, sdkRoot, nil), clusters)
		if err != nil {
			t.Fatal(err)
		}
		var patched struct {
			ServerDirectories map[string][]string
		}
		clusterList.Range(func(path string, data *pipeline.Data[[]byte]) bool {
			err = json.Unmarshal(data.Content, &patched)
			return false
		})
		if err != nil {
			t.Fatal(err)
		}
		want := []string{
			"BASIC_INFORMATION_CLUSTER",
			"BRIDGED_DEVICE_BASIC_INFORMATION_CLUSTER",
			"EMPTY_DEFINE_CLUSTER",
		}
		if got := slices.Sorted(maps.Keys(patched.ServerDirectories)); !slices.Equal(got, want) {
			t.Errorf("ServerDirectories keys = %v, want %v", got, want)
		}
	})

	t.Run("nil_cluster_defines_in_generator", func(t *testing.T) {
		cluster := matter.NewCluster(nil)
		cluster.ID = matter.NewNumber(0xFFF1FC02)
		cluster.Name = "Empty Define"
		renderer := newConfiguratorRenderer(&TemplateGenerator{}, &zap.Configurator{Errata: &errata.SDK{}})
		if err := renderer.populateCluster(etree.NewElement("cluster"), cluster); err != nil {
			t.Fatal(err)
		}
	})
}
