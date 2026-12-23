package sdk

import (
	"testing"

	"github.com/project-chip/alchemy/errata"
	"github.com/project-chip/alchemy/matter"
	"github.com/project-chip/alchemy/matter/constraint"
	"github.com/project-chip/alchemy/matter/spec"
	"github.com/project-chip/alchemy/matter/types"
)

func newLabelClusterTestSpec() (*spec.Specification, *matter.Cluster, *matter.Cluster, *matter.Cluster, *matter.Struct, *matter.Field) {
	labelCluster := matter.NewCluster(nil)
	labelCluster.Name = "Label"

	labelStruct := matter.NewStruct(nil, labelCluster)
	labelStruct.Name = "LabelStruct"
	labelCluster.Structs = append(labelCluster.Structs, labelStruct)

	fixedLabelCluster := matter.NewCluster(nil)
	fixedLabelCluster.Name = "Fixed Label"
	fixedLabelStruct := labelStruct.CloneTo(fixedLabelCluster)
	fixedLabelCluster.Structs = append(fixedLabelCluster.Structs, fixedLabelStruct)
	fixedLabelAttr := matter.NewAttribute(nil, fixedLabelCluster)
	fixedLabelAttr.Name = "LabelList"
	fixedLabelAttr.Type = &types.DataType{
		BaseType:  types.BaseDataTypeList,
		EntryType: &types.DataType{Name: "LabelStruct", BaseType: types.BaseDataTypeCustom, Entity: fixedLabelStruct},
	}
	fixedLabelCluster.Attributes = append(fixedLabelCluster.Attributes, fixedLabelAttr)

	userLabelCluster := matter.NewCluster(nil)
	userLabelCluster.Name = "User Label"
	userLabelStruct := labelStruct.CloneTo(userLabelCluster)
	userLabelCluster.Structs = append(userLabelCluster.Structs, userLabelStruct)
	userLabelAttr := matter.NewAttribute(nil, userLabelCluster)
	userLabelAttr.Name = "LabelList"
	userLabelAttr.Type = &types.DataType{
		BaseType:  types.BaseDataTypeList,
		EntryType: &types.DataType{Name: "LabelStruct", BaseType: types.BaseDataTypeCustom, Entity: userLabelStruct},
	}
	userLabelCluster.Attributes = append(userLabelCluster.Attributes, userLabelAttr)

	s := &spec.Specification{
		ClustersByName: map[string]*matter.Cluster{
			"Label":       labelCluster,
			"Fixed Label": fixedLabelCluster,
			"User Label":  userLabelCluster,
		},
		DataTypeRefs: spec.NewEntityRefs[types.Entity](),
	}
	return s, labelCluster, fixedLabelCluster, userLabelCluster, labelStruct, userLabelAttr
}

func TestPatchLabelClusterSharesStructForZAP(t *testing.T) {
	s, labelCluster, fixedLabelCluster, userLabelCluster, labelStruct, userLabelAttr := newLabelClusterTestSpec()

	patchLabelCluster(s, applyErrataOptions{skipSharedEntities: false})

	if len(labelCluster.Structs) != 0 {
		t.Fatalf("expected Label cluster structs to be empty, got %d", len(labelCluster.Structs))
	}
	if len(fixedLabelCluster.Structs) != 1 || fixedLabelCluster.Structs[0] != labelStruct {
		t.Fatalf("expected Fixed Label to own LabelStruct, got %v", fixedLabelCluster.Structs)
	}
	if len(userLabelCluster.Structs) != 0 {
		t.Fatalf("expected User Label not to have a cloned LabelStruct, got %d", len(userLabelCluster.Structs))
	}
	if userLabelAttr.Type.EntryType.Entity != labelStruct {
		t.Fatalf("expected User Label attribute to still reference Fixed Label's LabelStruct")
	}
}

func TestPatchLabelClusterClonesStructWhenSkippingSharedEntities(t *testing.T) {
	s, labelCluster, fixedLabelCluster, userLabelCluster, labelStruct, userLabelAttr := newLabelClusterTestSpec()

	patchLabelCluster(s, applyErrataOptions{skipSharedEntities: true})

	if len(labelCluster.Structs) != 0 {
		t.Fatalf("expected Label cluster structs to be empty, got %d", len(labelCluster.Structs))
	}
	if len(fixedLabelCluster.Structs) != 1 || fixedLabelCluster.Structs[0] != labelStruct {
		t.Fatalf("expected Fixed Label to own LabelStruct, got %v", fixedLabelCluster.Structs)
	}
	if len(userLabelCluster.Structs) != 1 {
		t.Fatalf("expected User Label to have cloned LabelStruct, got %d", len(userLabelCluster.Structs))
	}
	clone := userLabelCluster.Structs[0]
	if clone == labelStruct {
		t.Fatalf("expected User Label struct to be a distinct clone")
	}
	if clone.Name != "LabelStruct" {
		t.Fatalf("expected cloned struct name to be LabelStruct, got %q", clone.Name)
	}
	if userLabelAttr.Type.EntryType.Entity != clone {
		t.Fatalf("expected User Label attribute to reference cloned LabelStruct")
	}
}

func TestApplyErrataToFieldFallback(t *testing.T) {
	tests := []struct {
		name      string
		fallback  string
		wantBlank bool
		wantValue string
	}{
		{name: "unset keeps spec fallback", fallback: "", wantValue: "5"},
		{name: "value replaces spec fallback", fallback: "7", wantValue: "7"},
		{name: "none clears spec fallback", fallback: "none", wantBlank: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			field := matter.NewField(nil, nil, types.EntityTypeStructField)
			field.Fallback = constraint.ParseLimit("5")

			err := (&patch{}).applyErrataToField(field, &errata.SDKType{Fallback: tt.fallback})
			if err != nil {
				t.Fatalf("applyErrataToField returned error: %v", err)
			}

			if tt.wantBlank {
				// Blank is what a spec table yields for an empty Fallback cell.
				if !constraint.IsBlankLimit(field.Fallback) {
					t.Fatalf("expected blank fallback, got %#v", field.Fallback)
				}
				return
			}
			if got := field.Fallback.ASCIIDocString(nil); got != tt.wantValue {
				t.Fatalf("expected fallback %q, got %q", tt.wantValue, got)
			}
		})
	}
}
