package sdk

import (
	"log/slog"
	"slices"
	"strings"

	"github.com/project-chip/alchemy/asciidoc/parse"
	"github.com/project-chip/alchemy/internal/text"
	"github.com/project-chip/alchemy/matter"
	"github.com/project-chip/alchemy/matter/spec"
	"github.com/project-chip/alchemy/matter/types"
)

// patchMiscellaneousErrata is a grab bag of oddities in the spec that need to be corrected for use in the SDK
func patchMiscellaneousErrata(spec *spec.Specification, options applyErrataOptions) {
	patchLabelCluster(spec, options)
	patchLevelControlCluster(spec)
}

func patchLabelCluster(spec *spec.Specification, options applyErrataOptions) {
	/*
		Another hacky workaround: the spec defines LabelStruct under a base cluster called Label Cluster, but the
		ZAP XML has this struct under Fixed Label (shared with User Label), while Matter IDL expects it under both
		Fixed Label and User Label.
	*/
	fixedLabelCluster, ok := spec.ClustersByName["Fixed Label"]
	if !ok {
		slog.Warn("Could not find Fixed Label cluster")
		return
	}
	userLabelCluster, ok := spec.ClustersByName["User Label"]
	if !ok {
		slog.Warn("Could not find User Label cluster")
		return
	}
	labelCluster, ok := spec.ClustersByName["Label"]
	if !ok {
		slog.Warn("Could not find Label cluster")
		return
	}
	for i, s := range labelCluster.Structs {
		if s.Name == "LabelStruct" {
			// Remove any inherited copy of LabelStruct on Fixed Label before moving the canonical one there.
			var oldFixed *matter.Struct
			for j, fs := range fixedLabelCluster.Structs {
				if fs.Name == "LabelStruct" {
					oldFixed = fs
					fixedLabelCluster.Structs = slices.Delete(fixedLabelCluster.Structs, j, j+1)
					break
				}
			}
			fixedLabelCluster.MoveStruct(s)
			spec.DataTypeRefs.Add(fixedLabelCluster, s)
			if oldFixed != nil {
				redirectStructRefs(fixedLabelCluster, oldFixed, s)
			}

			// Find any inherited copy of LabelStruct on User Label.
			var userStruct *matter.Struct
			userStructIndex := -1
			for j, us := range userLabelCluster.Structs {
				if us.Name == "LabelStruct" {
					userStruct = us
					userStructIndex = j
					break
				}
			}

			if options.skipSharedEntities {
				if userStruct == nil {
					userStruct = s.CloneTo(userLabelCluster)
					userLabelCluster.MoveStruct(userStruct)
				}
				spec.DataTypeRefs.Add(userLabelCluster, userStruct)
				redirectStructRefs(userLabelCluster, s, userStruct)
			} else {
				if userStructIndex >= 0 {
					userLabelCluster.Structs = slices.Delete(userLabelCluster.Structs, userStructIndex, userStructIndex+1)
					redirectStructRefs(userLabelCluster, userStruct, s)
				}
				// Ensure User Label's LabelStruct fields resolve to Fixed Label's LabelStruct.
				userLabelCluster.TraverseDataTypes(func(parent, entity types.Entity) parse.SearchShould {
					if field, ok := parent.(*matter.Field); ok {
						fieldType := field.Type
						if fieldType != nil && fieldType.IsArray() {
							fieldType = fieldType.EntryType
						}
						if fieldType != nil && fieldType.Name == "LabelStruct" {
							fieldType.Entity = s
						}
					}
					return parse.SearchShouldContinue
				})
				spec.DataTypeRefs.Add(userLabelCluster, s)
			}

			labelCluster.Structs = slices.Delete(labelCluster.Structs, i, i+1)
			break
		}
	}
}

func redirectStructRefs(cluster *matter.Cluster, from, to *matter.Struct) {
	cluster.TraverseDataTypes(func(parent, entity types.Entity) parse.SearchShould {
		if entity == from {
			switch parent := parent.(type) {
			case *matter.Field:
				fieldType := parent.Type
				if fieldType == nil {
					return parse.SearchShouldContinue
				}
				if fieldType.IsArray() {
					fieldType = fieldType.EntryType
				}
				if fieldType == nil {
					return parse.SearchShouldContinue
				}
				fieldType.Entity = to
			}
		}
		return parse.SearchShouldContinue
	})
}

func patchLevelControlCluster(spec *spec.Specification) {
	levelControlCluster, ok := spec.ClustersByID[0x0008]
	if !ok {
		slog.Warn("Unable to patch Level Control cluster; not found")
		return
	}
	// Level Control cluster has a series of OnOff commands that are spec'd to have the same parameters as their non-OnOff versions,
	// but those parameters aren't explicitly listed in the spec, so we copy them over
	for _, c := range levelControlCluster.Commands {
		if !text.HasCaseInsensitiveSuffix(c.Name, "WithOnOff") {
			continue
		}
		if len(c.Fields) > 0 {
			// Assume that if we have fields already, this has been fixed in the spec
			continue
		}
		baseName := text.TrimCaseInsensitiveSuffix(c.Name, "WithOnOff")
		var matchingCommand *matter.Command
		for _, mc := range levelControlCluster.Commands {
			if strings.EqualFold(mc.Name, baseName) {
				matchingCommand = mc
				break
			}
		}
		if matchingCommand == nil {
			slog.Warn("Unable to find matching command for Level Control cluster", slog.String("commandName", c.Name))
			continue
		}
		for _, f := range matchingCommand.Fields {
			clone := f.CloneTo(c)
			clone.Type.Entity = f.Type.Entity
			c.Fields = append(c.Fields, clone)
		}
	}
}
