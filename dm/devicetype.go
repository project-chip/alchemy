package dm

import (
	"bytes"
	"fmt"
	"log/slog"
	"maps"
	"path/filepath"
	"slices"
	"strings"

	"github.com/beevik/etree"
	"github.com/project-chip/alchemy/asciidoc"
	"github.com/project-chip/alchemy/matter"
	"github.com/project-chip/alchemy/matter/conformance"
	"github.com/project-chip/alchemy/matter/spec"
	"github.com/project-chip/alchemy/matter/types"
)

type deviceTypeRequirements struct {
	requirement           *matter.DeviceTypeRequirement
	clusterRequirements   []*matter.DeviceTypeClusterRequirement
	conditionRequirements []*matter.ConditionRequirement
	elementRequirements   []*matter.DeviceTypeElementRequirement
	tagRequirements       []*matter.DeviceTypeTagRequirement
}

type requiredDeviceTypes map[*matter.DeviceType]*deviceTypeRequirements

func (rdt requiredDeviceTypes) require(dt *matter.DeviceType) *deviceTypeRequirements {
	dtr, ok := rdt[dt]
	if !ok {
		dtr = &deviceTypeRequirements{}
		rdt[dt] = dtr
	}
	return dtr
}

func getDeviceTypePath(dmRoot string, path asciidoc.Path, deviceTypeName string) string {
	p := path.Base()
	file := strings.TrimSuffix(p, path.Ext())
	if len(deviceTypeName) > 0 {
		file += "-" + deviceTypeName
	}
	return filepath.Join(dmRoot, fmt.Sprintf("/device_types/%s.xml", file))
}

func renderDeviceType(spec *spec.Specification, deviceType *matter.DeviceType) (output string, err error) {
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
	if deviceType.Class != "" || deviceType.Scope != "" || deviceType.SupersetOf != "" {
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
			if condition.ID.Valid() {
				cx.CreateAttr("id", condition.ID.HexString())
			}
			cx.CreateAttr("name", condition.Feature)
			cx.CreateAttr("summary", scrubDescription(condition.Description))
		}
	}

	dtrs := make(requiredDeviceTypes)

	for _, cr := range deviceType.ConditionRequirements {
		if cr.Condition == nil || cr.DeviceType == nil {
			continue
		}
		dtr := dtrs.require(cr.DeviceType)
		dtr.conditionRequirements = append(dtr.conditionRequirements, cr)
	}

	for _, dr := range deviceType.DeviceTypeRequirements {
		if dr.DeviceType == nil {
			continue
		}
		dtr := dtrs.require(dr.DeviceType)
		dtr.requirement = dr
	}

	for _, cr := range deviceType.ComposedDeviceTypeClusterRequirements {
		dtr := dtrs.require(cr.DeviceType)
		dtr.clusterRequirements = append(dtr.clusterRequirements, cr)
	}

	for _, er := range deviceType.ComposedDeviceTypeElementRequirements {
		dtr := dtrs.require(er.DeviceType)
		dtr.elementRequirements = append(dtr.elementRequirements, er)
	}

	for _, tr := range deviceType.ComposedDeviceTagRequirements {
		dtr := dtrs.require(tr.DeviceType)
		dtr.tagRequirements = append(dtr.tagRequirements, tr)
	}

	requiredClusters := make(map[*matter.Cluster][]*matter.ClusterRequirement)
	requiredElements := make(map[*matter.ClusterRequirement][]*matter.ElementRequirement)
	for _, cr := range deviceType.ClusterRequirements {
		if cr.Cluster == nil {
			continue
		}
		requiredClusters[cr.Cluster] = append(requiredClusters[cr.Cluster], cr)
	}
	for _, er := range deviceType.ElementRequirements {
		if er.Cluster == nil {
			continue
		}
		crs, ok := requiredClusters[er.Cluster]
		if ok {
			var serverRequirement *matter.ClusterRequirement
			for _, cr := range crs {
				if cr.Interface == matter.InterfaceServer {
					serverRequirement = cr
					break
				}
			}
			if serverRequirement != nil {
				requiredElements[serverRequirement] = append(requiredElements[serverRequirement], er)
				continue
			}
		}

		if er.ClusterRequirement != nil && er.Cluster != nil {
			requiredClusters[er.Cluster] = append(requiredClusters[er.Cluster], er.ClusterRequirement)
			requiredElements[er.ClusterRequirement] = append(requiredElements[er.ClusterRequirement], er)
			continue
		}

		// This is an element on a cluster that isn't referred to by the cluster requirements
		// We'll make one up for the purposes of rendering the XML
		cr := &matter.ClusterRequirement{
			Cluster:     er.Cluster,
			ClusterRef:  er.ClusterRef,
			Conformance: er.ClusterRequirement.Conformance,
			Interface:   matter.InterfaceServer,
		}
		requiredClusters[er.Cluster] = append(requiredClusters[er.Cluster], cr)
		requiredElements[cr] = append(requiredElements[cr], er)
	}

	if len(requiredClusters) > 0 {
		cx := c.CreateElement("clusters")
		reqs := make([]*matter.ClusterRequirement, 0, len(requiredClusters))
		for _, cr := range requiredClusters {
			reqs = append(reqs, cr...)
		}
		slices.SortStableFunc(reqs, sortClusterRequirements)
		for _, cr := range reqs {
			err = renderClusterRequirement(cx, deviceType, cr.Cluster, cr.ClusterRef, cr.Interface, cr.Quality, cr.Conformance, requiredElements[cr])
			if err != nil {
				return
			}
		}
	}

	directRequirements := dtrs[deviceType]

	if directRequirements != nil {
		if len(directRequirements.conditionRequirements) > 0 {
			cre := c.CreateElement("conditionRequirements")
			for _, cr := range directRequirements.conditionRequirements {
				err = renderConditionRequirement(cre, cr)
				if err != nil {
					return
				}
			}
		}
	}

	var tagRequirements []*matter.TagRequirement
	for _, tr := range deviceType.TagRequirements {
		if tr.Namespace == nil || tr.SemanticTag == nil {
			continue
		}
		tagRequirements = append(tagRequirements, tr)
	}
	if len(tagRequirements) > 0 {
		err = renderTagRequirements(c, tagRequirements)
		if err != nil {
			return
		}
	}

	deviceTypes := make([]*matter.DeviceType, 0, len(dtrs))
	for dt := range dtrs {
		if dt == deviceType {
			continue
		}
		deviceTypes = append(deviceTypes, dt)
	}
	slices.SortStableFunc(deviceTypes, func(a, b *matter.DeviceType) int {
		return strings.Compare(a.Name, b.Name)
	})

	if len(deviceTypes) > 0 {
		cx := c.CreateElement("composedDeviceTypes")

		composedDevices := make(map[matter.DeviceTypeRequirementLocation][]*matter.DeviceType)

		for _, dt := range deviceTypes {
			var location matter.DeviceTypeRequirementLocation
			dtr := dtrs[dt]
			if dtr.requirement != nil {
				location = dtr.requirement.Location
			} else {
				switch dt {
				case spec.BaseDeviceType:
					location = matter.DeviceTypeRequirementLocationDeviceEndpoint
				case spec.RootNodeDeviceType:
					location = matter.DeviceTypeRequirementLocationRootEndpoint
				}
			}
			composedDevices[location] = append(composedDevices[location], dt)
		}

		locations := slices.Collect(maps.Keys(composedDevices))
		slices.Sort(locations)

		for _, location := range locations {
			parent := cx

			dts := composedDevices[location]
			slices.SortStableFunc(dts, func(a, b *matter.DeviceType) int {
				return strings.Compare(a.Name, b.Name)
			})
			switch location {
			case matter.DeviceTypeRequirementLocationRootEndpoint:
				parent = cx.CreateElement("root")
			case matter.DeviceTypeRequirementLocationChildEndpoint:
				parent = cx.CreateElement("children")
			case matter.DeviceTypeRequirementLocationDescendantEndpoint:
				parent = cx.CreateElement("descendants")
			case matter.DeviceTypeRequirementLocationDeviceEndpoint:
				parent = cx.CreateElement("utility")
			}

			for _, dt := range dts {
				err = renderComposedDeviceType(parent, dt, dtrs[dt])
				if err != nil {
					return
				}
			}
		}
	}

	x.Indent(2)

	var b bytes.Buffer
	_, err = x.WriteTo(&b)
	output = b.String()
	return
}

func renderComposedDeviceType(parent *etree.Element, dt *matter.DeviceType, dtr *deviceTypeRequirements) (err error) {
	dte := parent.CreateElement("deviceType")
	if dt.ID.Valid() {
		dte.CreateAttr("deviceTypeId", dt.ID.HexString())
	}
	dte.CreateAttr("deviceTypeName", dt.Name)
	if dtr.requirement != nil {
		if dtr.requirement.AllowsSuperset {
			dte.CreateAttr("allowSuperset", "true")
		}
		renderConformanceElement(dtr.requirement.Conformance, dte, dt)
		renderConstraint(dtr.requirement.Constraint, nil, dte, dtr.requirement)
	}

	if len(dtr.conditionRequirements) > 0 {
		cre := dte.CreateElement("conditionRequirements")
		for _, cr := range dtr.conditionRequirements {
			err = renderConditionRequirement(cre, cr)
			if err != nil {
				return
			}
		}
	}
	requiredDeviceClusters := make(map[*matter.Cluster]*matter.DeviceTypeClusterRequirement)
	requiredDeviceElements := make(map[*matter.DeviceTypeClusterRequirement][]*matter.ElementRequirement)
	for _, cr := range dtr.clusterRequirements {
		if cr.Cluster == nil {
			continue
		}
		requiredDeviceClusters[cr.Cluster] = cr
		requiredDeviceElements[cr] = nil
	}
	for _, er := range dtr.elementRequirements {
		if er.ElementRequirement.Cluster == nil {
			continue
		}
		dcr, ok := requiredDeviceClusters[er.ElementRequirement.Cluster]
		if ok {
			requiredDeviceElements[dcr] = append(requiredDeviceElements[dcr], er.ElementRequirement)
			continue
		}
		// This is a cluster that isn't referred to by the cluster requirements on composed devices section
		// We'll make one up for the purposes of rendering the XML
		dcr = &matter.DeviceTypeClusterRequirement{
			Cluster:     er.ElementRequirement.Cluster,
			ClusterRef:  er.ElementRequirement.ClusterRef,
			Conformance: er.ElementRequirement.ClusterRequirement.Conformance,
		}
		requiredDeviceClusters[er.ElementRequirement.Cluster] = dcr
		requiredDeviceElements[dcr] = append(requiredDeviceElements[dcr], er.ElementRequirement)
	}
	if len(requiredDeviceClusters) > 0 {
		cre := dte.CreateElement("clusterRequirements")
		rcs := slices.Collect(maps.Keys(requiredDeviceClusters))
		slices.SortStableFunc(rcs, func(a *matter.Cluster, b *matter.Cluster) int {
			if a.ID != nil && b.ID != nil {
				return a.ID.Compare(b.ID)
			}
			return strings.Compare(a.Name, b.Name)
		})
		for _, c := range rcs {
			dcr := requiredDeviceClusters[c]
			ers := requiredDeviceElements[dcr]
			err = renderClusterRequirement(cre, dt, dcr.Cluster, dcr.ClusterRef, matter.InterfaceUnknown, dcr.Quality, dcr.Conformance, ers)
			if err != nil {
				return
			}
		}
	}
	var tagRequirements []*matter.TagRequirement
	for _, tr := range dtr.tagRequirements {
		if tr.TagRequirement.Namespace == nil || tr.TagRequirement.SemanticTag == nil {
			continue
		}
		tagRequirements = append(tagRequirements, tr.TagRequirement)
	}
	if len(tagRequirements) > 0 {
		err = renderTagRequirements(dte, tagRequirements)
		if err != nil {
			return
		}
	}
	return
}

func renderTagRequirements(parent *etree.Element, tagRequirements []*matter.TagRequirement) (err error) {
	cx := parent.CreateElement("tagRequirements")
	slices.SortStableFunc(tagRequirements, func(a *matter.TagRequirement, b *matter.TagRequirement) int {
		if a.Namespace != b.Namespace {
			return strings.Compare(a.Namespace.Name, b.Namespace.Name)
		}
		return strings.Compare(a.SemanticTag.Name, b.SemanticTag.Name)
	})
	for _, tr := range tagRequirements {
		tx := cx.CreateElement("tag")
		tx.CreateAttr("namespace", tr.Namespace.Name)
		tx.CreateAttr("namespaceId", tr.Namespace.ID.HexString())
		tx.CreateAttr("tag", tr.SemanticTag.Name)
		tx.CreateAttr("tagId", tr.SemanticTag.ID.HexString())
		err = renderConstraint(tr.Constraint, nil, tx, nil)
		if err != nil {
			return
		}
		err = renderConformanceElement(tr.Conformance, tx, nil)
		if err != nil {
			return
		}
	}
	return
}

func renderConditionRequirement(parent *etree.Element, cr *matter.ConditionRequirement) (err error) {
	cre := parent.CreateElement("conditionRequirement")
	if cr.Condition.ID.Valid() {
		cre.CreateAttr("id", cr.Condition.ID.HexString())
	}
	cre.CreateAttr("name", cr.Condition.Feature)
	err = renderConformanceElement(cr.Conformance, cre, nil)
	return
}

func renderClusterRequirement(parent *etree.Element, deviceType *matter.DeviceType, cluster *matter.Cluster, clusterRef matter.EntityReference, iface matter.Interface, quality matter.QualityValue, conformance conformance.Conformance, elementRequirements []*matter.ElementRequirement) (err error) {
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
	err = renderElementRequirements(deviceType, elementRequirements, clusterRef, clx)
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

func renderElementRequirements(deviceType *matter.DeviceType, elementRequirements []*matter.ElementRequirement, clusterRef matter.EntityReference, clx *etree.Element) (err error) {
	var featureRequirements []*matter.ElementRequirement
	var attributeRequirements []*matter.ElementRequirement
	var commandRequirements []*commandRequirement
	var eventRequirements []*matter.ElementRequirement
	for _, er := range elementRequirements {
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
			err = renderAttributeRequirement(ar, erx)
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

func renderAttributeRequirement(er *matter.ElementRequirement, parent *etree.Element) (err error) {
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
