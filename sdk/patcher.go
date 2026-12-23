package sdk

import (
	"fmt"
	"log/slog"
	"strings"

	"github.com/project-chip/alchemy/asciidoc/parse"
	"github.com/project-chip/alchemy/errata"
	"github.com/project-chip/alchemy/matter"
	"github.com/project-chip/alchemy/matter/conformance"
	"github.com/project-chip/alchemy/matter/constraint"
	"github.com/project-chip/alchemy/matter/spec"
	"github.com/project-chip/alchemy/matter/types"
)

type ApplyErrataOption func(*applyErrataOptions)

type applyErrataOptions struct {
	skipSharedEntities bool
}

func WithSkipSharedEntities(skip bool) ApplyErrataOption {
	return func(o *applyErrataOptions) {
		o.skipSharedEntities = skip
	}
}

type Patcher struct {
	options applyErrataOptions

	bitRenames   map[bitRef]string
	forcedGlobal map[types.Entity]types.Entity
}

// bitRef names a bit by its bitmap and position, because data model resolution can replace a bitmap's bits with copies (Bitmap.Inherit)
type bitRef struct {
	bitmap *matter.Bitmap
	bit    string
}

func (ref bitRef) rename(name string) error {
	for _, b := range ref.bitmap.Bits {
		if b.Bit() == ref.bit {
			b.SetName(name)
			return nil
		}
	}
	return fmt.Errorf("unable to apply override-name %q: bitmap %s no longer has bit %s", name, ref.bitmap.Name, ref.bit)
}

func NewPatcher(opts ...ApplyErrataOption) *Patcher {
	p := &Patcher{}
	for _, opt := range opts {
		opt(&p.options)
	}
	return p
}

type patch struct {
	spec *spec.Specification

	globalEnums   map[string]*matter.Enum
	globalBitmaps map[string]*matter.Bitmap
	globalStructs map[string]*matter.Struct

	// bitRenames, when set, collects bit override-names to apply after data model resolution; when nil, they apply at once
	bitRenames   map[bitRef]string
	forcedGlobal map[types.Entity]types.Entity
}

func (p *patch) patchGlobalObjects() (err error) {
	for entity := range p.spec.GlobalObjects {
		switch entity := entity.(type) {
		case *matter.Bitmap:
			p.globalBitmaps[entity.Name] = entity
		case *matter.Enum:
			p.globalEnums[entity.Name] = entity
		case *matter.Struct:
			p.globalStructs[entity.Name] = entity
		}
	}
	for entity, doc := range p.spec.GlobalObjects {
		errata := p.spec.Errata.Get(doc.Path.Relative)
		if errata == nil || !errata.SDK.HasSdkPatch() {
			continue
		}
		typeOverrides := errata.SDK.Types
		switch entity := entity.(type) {
		case *matter.Bitmap:
			p.applyErrataToBitmap(entity, typeOverrides)
		case *matter.Enum:
			p.applyErrataToEnum(entity, typeOverrides)
		case *matter.Struct:
			err = p.applyErrataToStruct(entity, typeOverrides)
			if err != nil {
				return err
			}
		case *matter.Command:
			err = p.applyErrataToCommand(entity, typeOverrides)
			if err != nil {
				return err
			}
		case *matter.Event:
			err = p.applyErrataToEvent(entity, typeOverrides)
			if err != nil {
				return err
			}
		}
	}
	return
}

func (patcher *Patcher) BeforeParse(spec *spec.Specification) (err error) {
	return
}

func (patcher *Patcher) AfterParse(spec *spec.Specification) (err error) {
	return
}

func (patcher *Patcher) BeforeDataModelResolution(spec *spec.Specification) (err error) {
	if spec.Errata == nil {
		return
	}
	patcher.bitRenames = make(map[bitRef]string)
	patcher.forcedGlobal = make(map[types.Entity]types.Entity)
	p := &patch{
		spec:          spec,
		globalEnums:   make(map[string]*matter.Enum),
		globalBitmaps: make(map[string]*matter.Bitmap),
		globalStructs: make(map[string]*matter.Struct),
		bitRenames:    patcher.bitRenames,
		forcedGlobal:  patcher.forcedGlobal,
	}
	err = p.patchGlobalObjects()
	if err != nil {
		return err
	}
	for path, errata := range spec.Errata.All() {
		if !errata.SDK.HasSdkPatch() {
			continue
		}
		typeOverrides := errata.SDK.Types
		extraTypes := errata.SDK.ExtraTypes
		doc, ok := spec.Docs[path]
		if !ok {
			slog.Warn("Errata refers to unknown document", "path", path)
			continue
		}
		entities := spec.EntitiesForDocument(doc)
		for _, entity := range entities {
			switch entity := entity.(type) {
			case *matter.Cluster:
				err = p.applyErrataToCluster(spec, entity, errata.SDK, patcher.options)
				if err != nil {
					return err
				}
			case *matter.Bitmap:
				p.applyErrataToBitmap(entity, typeOverrides)
			case *matter.Enum:
				p.applyErrataToEnum(entity, typeOverrides)
			case *matter.Struct:
				err = p.applyErrataToStruct(entity, typeOverrides)
				if err != nil {
					return err
				}
			case *matter.Command:
				err = p.applyErrataToCommand(entity, typeOverrides)
				if err != nil {
					return err
				}
			case *matter.Event:
				err = p.applyErrataToEvent(entity, typeOverrides)
				if err != nil {
					return err
				}
			case *matter.DeviceType:
				applyErrataToDeviceType(entity, typeOverrides)
			}
		}
		if extraTypes != nil {
			err = addExtraTypes(extraTypes, entities)
			if err != nil {
				return err
			}

		}
	}

	patchMiscellaneousErrata(spec, patcher.options)
	return
}

func (p *Patcher) AfterDataModelResolution(s *spec.Specification) (err error) {
	resolveAtomicOperations(s)
	if len(p.forcedGlobal) > 0 {
		for cluster := range s.Clusters {
			cluster.TraverseDataTypes(func(parent, entity types.Entity) parse.SearchShould {
				target, ok := p.forcedGlobal[entity]
				if !ok {
					return parse.SearchShouldContinue
				}
				switch parent := parent.(type) {
				case *matter.Field:
					fieldType := parent.Type
					if fieldType == nil {
						break
					}
					if fieldType.IsArray() {
						fieldType = fieldType.EntryType
					}
					if fieldType == nil {
						break
					}
					fieldType.Entity = target
					s.DataTypeRefs.Remove(cluster, entity)
					s.DataTypeRefs.Add(cluster, target)
				}
				return parse.SearchShouldContinue
			})
		}
		p.forcedGlobal = nil
	}
	// Bit renames wait for data model resolution too, but come before copying force-local types, so that copies keep them
	for ref, name := range p.bitRenames {
		err = ref.rename(name)
		if err != nil {
			return
		}
	}
	p.bitRenames = nil
	err = copyForceLocalTypes(s)
	if err != nil {
		return
	}
	// We save renames for after data model resolution so that existing names are resolved correctly
	spec.TraverseEntities(s, func(parentCluster *matter.Cluster, parent, entity types.Entity) parse.SearchShould {
		doc, ok := s.DocRefs[entity]
		if !ok {
			return parse.SearchShouldContinue
		}
		errata := s.Errata.Get(doc.Path.Relative)
		if errata == nil {
			return parse.SearchShouldContinue
		}
		if !errata.SDK.HasSdkPatch() {
			return parse.SearchShouldContinue
		}

		typeNames := errata.SDK.TypeNames
		switch entity := entity.(type) {
		case *matter.Cluster:
			entity.Name = applyTypeName(typeNames, entity.Name)
		case *matter.Bitmap:
			entity.Name = applyTypeName(typeNames, entity.Name)
		case *matter.Enum:
			entity.Name = applyTypeName(typeNames, entity.Name)
		case *matter.Struct:
			entity.Name = applyTypeName(typeNames, entity.Name)
		case *matter.Command:
			entity.Name = applyTypeName(typeNames, entity.Name)
		case *matter.Event:
			entity.Name = applyTypeName(typeNames, entity.Name)
		case *matter.DeviceType:
			entity.Name = applyTypeName(typeNames, entity.Name)
		}
		return parse.SearchShouldContinue
	})
	return
}

func (p *patch) applyErrataToCommand(st *matter.Command, typeOverrides *errata.SDKTypes) error {
	if typeOverrides != nil {
		override, ok := typeOverrides.Commands[st.Name]
		if !ok {
			return nil
		}
		if override.OverrideName != "" {
			st.Name = override.OverrideName
		}
		if override.Description != "" {
			st.Description = override.Description
		}
		if override.Conformance != "" {
			st.Conformance = conformance.ParseConformance(override.Conformance)
		}
		if override.Response != "" {
			st.Response = types.ParseDataType(override.Response, types.DataTypeRankScalar)
		}
		err := p.applyErrataToFields(st.Fields, override)
		if err != nil {
			return err
		}
		err = p.injectExtraFields(st, &st.Fields, types.EntityTypeCommandField, override.ExtraFields)
		if err != nil {
			return err
		}
	}
	return nil
}

func (p *patch) applyErrataToEvent(ev *matter.Event, typeOverrides *errata.SDKTypes) error {
	if typeOverrides != nil {
		override, ok := typeOverrides.Events[ev.Name]
		if !ok {
			return nil
		}
		if override.OverrideName != "" {
			ev.Name = override.OverrideName
		}
		if override.Description != "" {
			ev.Description = override.Description
		}
		if override.Priority != "" {
			ev.Priority = override.Priority
		}
		if override.Conformance != "" {
			ev.Conformance = conformance.ParseConformance(override.Conformance)
		}
		if override.FabricScoping != "" {
			switch strings.ToLower(override.FabricScoping) {
			case "none":
				ev.Access.FabricScoping = matter.FabricScopingUnscoped
			case "fabric-scoped":
				ev.Access.FabricScoping = matter.FabricScopingScoped
			default:
				return fmt.Errorf("unknown fabric scoping errata value: %q", override.FabricScoping)
			}
		}
		if override.FabricSensitivity != "" {
			switch strings.ToLower(override.FabricSensitivity) {
			case "none":
				ev.Access.FabricSensitivity = matter.FabricSensitivityInsensitive
			case "fabric-sensitive":
				ev.Access.FabricSensitivity = matter.FabricSensitivitySensitive
			default:
				return fmt.Errorf("unknown fabric sensitivity errata value: %q", override.FabricSensitivity)
			}
		}
		err := p.applyErrataToFields(ev.Fields, override)
		if err != nil {
			return err
		}
		err = p.injectExtraFields(ev, &ev.Fields, types.EntityTypeEventField, override.ExtraFields)
		if err != nil {
			return err
		}
	}
	return nil
}

func applyErrataToDeviceType(deviceType *matter.DeviceType, typeOverrides *errata.SDKTypes) {
	if typeOverrides == nil || typeOverrides.DeviceTypes == nil {
		return
	}
	override, ok := typeOverrides.DeviceTypes[deviceType.Name]
	if !ok || override == nil {
		return
	}
	if override.OverrideProfileID != "" {
		deviceType.ProfileID = override.OverrideProfileID
	}
}

func applyTypeName(typeNames map[string]string, name string) string {
	if len(typeNames) == 0 {
		return name
	}
	if override, ok := typeNames[name]; ok {
		return override
	}
	return name
}

func overrideQuality(override *errata.SDKType, defaultQuality matter.QualityValue) (matter.QualityValue, error) {
	if override.Quality == "" {
		return defaultQuality, nil
	}
	return parseErrataQuality(override.Quality)
}

// parseErrataQuality parses a quality string from errata, where "none" in any case means no qualities.
func parseErrataQuality(s string) (matter.QualityValue, error) {
	if strings.EqualFold(strings.TrimSpace(s), "none") {
		return matter.NewQualityValue(matter.QualityNone), nil
	}
	q := matter.ParseQuality(s)
	if q.Invalid {
		return matter.QualityValue{}, fmt.Errorf("invalid quality: %q", s)
	}
	return q, nil
}

// parseFallback treats a fallback of "none" as if the spec had left the Fallback cell blank.
func parseFallback(fallback string) constraint.Limit {
	if fallback == "none" {
		return &constraint.GenericLimit{}
	}
	return constraint.ParseLimit(fallback)
}

func overrideAccess(override *errata.SDKType, entityType types.EntityType, defaultAccess matter.Access) (matter.Access, error) {
	if override.Access == "" {
		return defaultAccess, nil
	}
	switch strings.ToLower(override.Access) {
	case "none":
		return matter.Access{}, nil
	default:
		access, parsed := spec.ParseAccess(override.Access, entityType)
		if parsed {
			return access, nil
		}
		return defaultAccess, fmt.Errorf("failed to parse access string %q for entity type %s", override.Access, entityType)
	}
}
