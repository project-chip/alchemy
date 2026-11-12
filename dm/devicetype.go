package dm

import (
	"bytes"
	"fmt"
	"log/slog"
	"path/filepath"
	"slices"
	"strings"

	"github.com/beevik/etree"
	"github.com/project-chip/alchemy/asciidoc"
	"github.com/project-chip/alchemy/internal"
	"github.com/project-chip/alchemy/matter"
	"github.com/project-chip/alchemy/matter/conformance"
	"github.com/project-chip/alchemy/matter/types"
)

func getDeviceTypePath(dmRoot string, path asciidoc.Path, deviceTypeName string) string {
	p := path.Base()
	file := strings.TrimSuffix(p, path.Ext())
	if len(deviceTypeName) > 0 {
		file += "-" + deviceTypeName
	}
	return filepath.Join(dmRoot, fmt.Sprintf("/device_types/%s.xml", file))
}

func renderDeviceType(deviceType *matter.DeviceType) (output string, err error) {
	x := etree.NewDocument()

	x.CreateProcInst("xml", `version="1.0"`)
	x.CreateComment(getLicense())
	c := x.CreateElement("deviceType")
	c.CreateAttr("xmlns:xsi", "http://www.w3.org/2001/XMLSchema-instance")
	c.CreateAttr("xsi:schemaLocation", "types types.xsd devicetype devicetype.xsd")
	if deviceType.ID != nil && deviceType.ID.Valid() {
		c.CreateAttr("id", deviceType.ID.HexString())
	}
	c.CreateAttr("name", deviceType.Name)
	mostRecentRevision := deviceType.Revisions.MostRecent()
	if mostRecentRevision != nil {
		c.CreateAttr("revision", mostRecentRevision.Number.IntString())
	}

	revs := c.CreateElement("revisionHistory")
	for _, r := range deviceType.Revisions {
		if r.Number.Valid() {
			rev := revs.CreateElement("revision")
			rev.CreateAttr("revision", r.Number.IntString())
			rev.CreateAttr("summary", scrubDescription(r.Description))
		}
	}
	if deviceType.Class != "" || deviceType.Scope != "" {
		class := c.CreateElement("classification")
		if deviceType.SupersetOf != "" {
			class.CreateAttr("superset", deviceType.SupersetOf)
		}
		if deviceType.Class != "" {
			class.CreateAttr("class", strings.ToLower(deviceType.Class))
		}
		if deviceType.Scope != "" {
			class.CreateAttr("scope", strings.ToLower(deviceType.Scope))
		}
	}

	if len(deviceType.Conditions) > 0 {
		conditions := c.CreateElement("conditions")
		for _, condition := range deviceType.Conditions {
			cx := conditions.CreateElement("condition")
			cx.CreateAttr("name", condition.Feature)
			cx.CreateAttr("summary", scrubDescription(condition.Description))
		}
	}

	if len(deviceType.ConditionRequirements) > 0 {
		reqs := make(map[*matter.DeviceType][]*matter.ConditionRequirement)
		for _, cr := range deviceType.ConditionRequirements {
			if cr.Condition != nil && cr.DeviceType != nil {
				reqs[cr.DeviceType] = append(reqs[cr.DeviceType], cr)
			}
		}
		if len(reqs) > 0 {
			cre := c.CreateElement("conditionRequirements")
			for dt := range internal.IterateMapAlphabetically(reqs, func(dt *matter.DeviceType) string {
				return dt.Name
			}) {
				dte := cre.CreateElement("deviceType")
				if dt.ID.Valid() {
					dte.CreateAttr("id", dt.ID.HexString())
				}
				dte.CreateAttr("name", dt.Name)
				for _, cr := range reqs[dt] {
					cre := dte.CreateElement("conditionRequirement")
					cre.CreateAttr("name", cr.Condition.Feature)
					err = renderConformanceElement(cr.Conformance, cre, nil)
					if err != nil {
						return
					}
				}
			}
		}
	}

	if len(deviceType.ClusterRequirements) > 0 {
		cx := c.CreateElement("clusters")
		reqs := make([]*matter.ClusterRequirement, len(deviceType.ClusterRequirements))
		copy(reqs, deviceType.ClusterRequirements)
		slices.SortStableFunc(reqs, sortClusterRequirements)
		for _, cr := range reqs {
			err = renderClusterRequirement(cx, deviceType, cr.Cluster, cr.ClusterRef, cr.Interface, cr.Quality, cr.Conformance)
			if err != nil {
				return
			}
		}
	}

	type deviceTypeRequirements struct {
		clusterRequirements []*matter.DeviceTypeClusterRequirement
		elementRequirements map[*matter.Cluster][]*matter.ElementRequirement
	}

	dtrs := make(map[*matter.DeviceType]*deviceTypeRequirements)

	for _, cr := range deviceType.ComposedDeviceTypeClusterRequirements {
		if cr.DeviceType == nil {
			continue
		}
		if cr.Cluster == nil {
			continue
		}

		dtr, ok := dtrs[cr.DeviceType]
		if !ok {
			dtr = &deviceTypeRequirements{}
			dtrs[cr.DeviceType] = dtr
		}
		dtr.clusterRequirements = append(dtr.clusterRequirements, cr)
	}

	for _, er := range deviceType.ComposedDeviceTypeElementRequirements {
		if er.DeviceType == nil {
			continue
		}
		if er.ElementRequirement.Cluster == nil {
			continue
		}
		dtr, ok := dtrs[er.DeviceType]
		if !ok {
			continue
		}
		if dtr.elementRequirements == nil {
			dtr.elementRequirements = make(map[*matter.Cluster][]*matter.ElementRequirement)
		}
		dtr.elementRequirements[er.ElementRequirement.Cluster] = append(dtr.elementRequirements[er.ElementRequirement.Cluster], er.ElementRequirement)

	}

	if len(dtrs) > 0 {
		cx := c.CreateElement("composedDeviceTypes")
		deviceTypes := make([]*matter.DeviceType, 0, len(dtrs))
		for _, dtr := range dtrs {
			deviceTypes = append(deviceTypes, dtr.clusterRequirements[0].DeviceType)
		}
		slices.SortStableFunc(deviceTypes, func(a, b *matter.DeviceType) int {
			return strings.Compare(a.Name, b.Name)
		})
		for _, dt := range deviceTypes {
			dtr, ok := dtrs[dt]
			if !ok {
				continue
			}
			dte := cx.CreateElement("deviceType")
			if dt.ID.Valid() {
				dte.CreateAttr("deviceTypeId", dt.ID.HexString())
			}
			dte.CreateAttr("deviceTypeName", dt.Name)
			if len(dtr.clusterRequirements) > 0 {
				crx := dte.CreateElement("clusterRequirements")
				reqs := make([]*matter.DeviceTypeClusterRequirement, len(dtr.clusterRequirements))
				copy(reqs, dtr.clusterRequirements)
				slices.SortStableFunc(reqs, func(a, b *matter.DeviceTypeClusterRequirement) int {
					cmp := a.Cluster.ID.Compare(b.Cluster.ID)
					if cmp != 0 {
						return cmp
					}
					return a.Interface.Compare(b.Interface)
				})
				for _, cr := range reqs {
					err = renderClusterRequirement(crx, dt, cr.Cluster, cr.ClusterRef, matter.InterfaceUnknown, cr.Quality, cr.Conformance)
					if err != nil {
						return
					}
				}
			}
		}

	}

	if len(deviceType.ComposedDeviceTypeClusterRequirements) > 0 {
		cx := c.CreateElement("composedDeviceTypes")
		reqs := make([]*matter.ClusterRequirement, len(deviceType.ClusterRequirements))
		copy(reqs, deviceType.ClusterRequirements)
		slices.SortStableFunc(reqs, sortClusterRequirements)
		for _, cr := range reqs {
			err = renderClusterRequirement(cx, deviceType, cr.Cluster, cr.ClusterRef, cr.Interface, cr.Quality, cr.Conformance)
			if err != nil {
				return
			}
		}
	}

	x.Indent(2)

	var b bytes.Buffer
	_, err = x.WriteTo(&b)
	output = b.String()
	return
}

func renderClusterRequirement(parent *etree.Element, deviceType *matter.DeviceType, cluster *matter.Cluster, clusterRef matter.EntityReference, iface matter.Interface, quality matter.QualityValue, conformance conformance.Conformance) (err error) {
	clx := parent.CreateElement("cluster")
	if cluster != nil {
		clx.CreateAttr("id", cluster.ID.HexString())
		clx.CreateAttr("name", cluster.Name)
	} else {
		clx.CreateAttr("id", clusterRef.ID.HexString())
		clx.CreateAttr("name", clusterRef.Name)
	}
	switch iface {
	case matter.InterfaceClient:
		clx.CreateAttr("side", "client")
	case matter.InterfaceServer:
		clx.CreateAttr("side", "server")
	}

	renderQuality(clx, quality)
	err = renderConformanceElement(conformance, clx, nil)
	if err != nil {
		return
	}
	err = renderElementRequirements(deviceType, clusterRef, clx)
	if err != nil {
		return
	}
	return
}

func sortClusterRequirements(a, b *matter.ClusterRequirement) int {
	cmp := a.ClusterRef.ID.Compare(b.ClusterRef.ID)
	if cmp != 0 {
		return cmp
	}
	return a.Interface.Compare(b.Interface)
}

type commandRequirement struct {
	command     *matter.Command
	requirement *matter.ElementRequirement
	fields      []*matter.ElementRequirement
}

func renderElementRequirements(deviceType *matter.DeviceType, clusterRef matter.EntityReference, clx *etree.Element) (err error) {
	var featureRequirements []*matter.ElementRequirement
	var attributeRequirements []*matter.ElementRequirement
	var commandRequirements []*commandRequirement
	var eventRequirements []*matter.ElementRequirement
	for _, er := range deviceType.ElementRequirements {
		if er.ClusterRef.ID.Equals(clusterRef.ID) {
			switch er.Element {
			case types.EntityTypeFeature:
				featureRequirements = append(featureRequirements, er)
			case types.EntityTypeAttribute:
				attributeRequirements = append(attributeRequirements, er)
			case types.EntityTypeEvent:
				eventRequirements = append(eventRequirements, er)
			case types.EntityTypeCommand, types.EntityTypeCommandField:
				var cmd *matter.Command
				if er.Entity == nil {
				}
				switch entity := er.Entity.(type) {
				case *matter.Command:
					cmd = entity
				case *matter.Field:
					parent := entity.Parent()
					var isCommand bool
					cmd, isCommand = parent.(*matter.Command)
					if !isCommand {
						slog.Warn("Missing parent command on element requirement", slog.String("deviceType", deviceType.Name), slog.String("commandName", er.ElementRef.Name), slog.String("clusterName", clusterRef.Name))
					}
				case nil:
				default:
					err = fmt.Errorf("unexpected entity type on command or command field requirement: %T", entity)
				}
				if cmd == nil {
					slog.Warn("Unknown command on element requirement", slog.String("deviceType", deviceType.Name), slog.String("commandName", er.ElementRef.Name), slog.String("clusterName", clusterRef.Name))
					break
				}
				var cr *commandRequirement
				for _, c := range commandRequirements {
					if c.command == cmd {
						cr = c
						break
					}
				}
				if cr == nil {
					cr = &commandRequirement{command: cmd}
					commandRequirements = append(commandRequirements, cr)
				}
				switch er.Element {
				case types.EntityTypeCommand:
					cr.requirement = er
				case types.EntityTypeCommandField:
					cr.fields = append(cr.fields, er)
				}
			}
		}
	}
	if len(featureRequirements) > 0 {
		erx := clx.CreateElement("features")
		for _, fr := range featureRequirements {
			ex := erx.CreateElement("feature")
			switch feature := fr.Entity.(type) {
			case *matter.Feature:
				ex.CreateAttr("code", feature.Code)
			case nil:
				slog.Warn("Unknown feature on element requirement", slog.String("deviceType", deviceType.Name), slog.String("featureName", fr.ElementRef.Name), slog.String("clusterName", clusterRef.Name))
				continue
			}
			err = renderConformanceElement(fr.Conformance, ex, nil)
			if err != nil {
				return
			}
		}
	}
	if len(attributeRequirements) > 0 {
		erx := clx.CreateElement("attributes")
		for _, ar := range attributeRequirements {
			err = renderAttributeRequirement(deviceType, ar, erx)
			if err != nil {
				return
			}
		}
	}
	if len(commandRequirements) > 0 {
		erx := clx.CreateElement("commands")

		slices.SortStableFunc(commandRequirements, func(a, b *commandRequirement) int {
			cmp := a.command.Direction.Compare(b.command.Direction)
			if cmp != 0 {
				return cmp
			}
			return a.command.ID.Compare(b.command.ID)
		})
		for _, cr := range commandRequirements {

			ex := erx.CreateElement("command")

			ex.CreateAttr("id", cr.command.ID.HexString())

			ex.CreateAttr("name", cr.command.Name)
			if cr.command != nil && cr.requirement != nil {
				err = renderConformanceElement(cr.requirement.Conformance, ex, nil)
				if err != nil {
					return
				}
			}
			for _, fr := range cr.fields {
				fx := ex.CreateElement("field")
				fx.CreateAttr("name", fr.ElementRef.Field)
				err = renderConformanceElement(fr.Conformance, fx, nil)
				if err != nil {
					return
				}
			}
		}

	}
	if len(eventRequirements) > 0 {
		erx := clx.CreateElement("events")
		for _, er := range eventRequirements {
			switch entity := er.Entity.(type) {
			case *matter.Event:
				ex := erx.CreateElement("event")
				ex.CreateAttr("id", entity.ID.HexString())
				ex.CreateAttr("name", entity.Name)
				err = renderConformanceElement(er.Conformance, ex, nil)
				if err != nil {
					return
				}
			case nil:
				slog.Warn("Unknown event on element requirement", slog.String("deviceType", deviceType.Name), slog.String("eventName", er.ElementRef.Name), slog.String("clusterName", clusterRef.Name))
			}
		}
	}

	return
}

func renderAttributeRequirement(deviceType *matter.DeviceType, er *matter.ElementRequirement, parent *etree.Element) (err error) {
	var code string
	var attribute *matter.Field
	var dataType *types.DataType
	if field, ok := er.Entity.(*matter.Field); ok {
		attribute = field
		dataType = field.Type
	} else if er.Cluster != nil {
		for _, a := range er.Cluster.Attributes {
			if a.Name == er.ElementRef.Name {
				attribute = a
				dataType = a.Type
				break
			}
		}
	}
	if attribute != nil {
		code = attribute.ID.HexString()
	}
	ex := parent.CreateElement("attribute")
	ex.CreateAttr("code", code)
	ex.CreateAttr("name", er.ElementRef.Name)

	renderAttributeAccess(ex, er.Access)
	renderQuality(ex, er.Quality)
	err = renderConformanceElement(er.Conformance, ex, er.Cluster)
	if err != nil {
		return
	}
	err = renderConstraint(er.Constraint, dataType, ex, er.Cluster)
	return
}
