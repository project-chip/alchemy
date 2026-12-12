package render

import (
	"encoding/json"
	"testing"

	"github.com/project-chip/alchemy/internal"
	"github.com/project-chip/alchemy/matter"
	"github.com/project-chip/alchemy/matter/conformance"
)

func TestPatchAttributeAccessInterfaceAttributesKeepsObjectEntries(t *testing.T) {
	cluster := matter.NewCluster(nil)
	cluster.Name = "Actions"
	for i, name := range []string{"ActionList", "SetupURL"} {
		attribute := matter.NewAttribute(nil, cluster)
		attribute.ID = matter.NewNumber(uint64(i))
		attribute.Name = name
		attribute.Conformance = conformance.Set{&conformance.Mandatory{}}
		cluster.Attributes = append(cluster.Attributes, attribute)
	}

	input := `{"attributeAccessInterfaceAttributes": {"Actions": [
		"ActionList",
		{"name": "SetupURL", "keepDefault": true},
		{"name": "FeatureMap", "keepDefault": true},
		{"name": "Removed", "keepDefault": true},
		"ClusterRevision"
	]}}`
	var o internal.JSONMap
	if err := json.Unmarshal([]byte(input), &o); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}

	p := &ZclPatcher{}
	p.patchAttributeAccessInterfaceAttributes(&o, map[string]*matter.Cluster{"Actions": cluster})

	out, err := json.Marshal(&o)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	want := `{"attributeAccessInterfaceAttributes":{"Actions":["ActionList",{"name":"SetupURL","keepDefault":true},{"name":"FeatureMap","keepDefault":true},"ClusterRevision"]}}`
	if string(out) != want {
		t.Errorf("got  %s\nwant %s", out, want)
	}
}
