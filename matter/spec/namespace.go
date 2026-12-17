package spec

import (
	"log/slog"

	"github.com/project-chip/alchemy/asciidoc"
	"github.com/project-chip/alchemy/asciidoc/parse"
	"github.com/project-chip/alchemy/internal/log"
	"github.com/project-chip/alchemy/internal/suggest"
	"github.com/project-chip/alchemy/internal/text"
	"github.com/project-chip/alchemy/matter"
	"github.com/project-chip/alchemy/matter/types"
)

// findNamespaceTables returns the table in namespace section s that gives the namespace's ID and name, and the table that lists its semantic tags.
func findNamespaceTables(reader asciidoc.Reader, d *asciidoc.Document, s *asciidoc.Section) (namespaceTable *TableInfo, valuesTable *TableInfo) {
	parse.SkimFunc(reader, s, reader.Children(s), func(t *asciidoc.Table) bool {
		ti, err := ReadTable(d, reader, t)
		if err != nil {
			return true
		}
		if ti.ColumnMap.HasAll(matter.TableColumnID, matter.TableColumnNamespace) {
			namespaceTable = ti
			return valuesTable != nil
		}
		if ti.ColumnMap.HasAll(matter.TableColumnID, matter.TableColumnName) {
			valuesTable = ti
			return namespaceTable != nil
		}
		return true
	})
	return
}

func readNamespaceIDAndName(reader asciidoc.Reader, namespaceTable *TableInfo) (id *matter.Number, name string, err error) {
	for row := range namespaceTable.ContentRows() {
		id, err = namespaceTable.ReadID(reader, row, matter.TableColumnID)
		if err != nil {
			return
		}
		name, err = namespaceTable.ReadString(reader, row, matter.TableColumnNamespace)
		if err != nil {
			return
		}
		name = text.TrimCaseInsensitiveSuffix(name, " Namespace")
		break
	}
	return
}

func (library *Library) toNamespace(reader asciidoc.Reader, d *asciidoc.Document, s *asciidoc.Section) (ns *matter.Namespace, err error) {
	namespaceTable, valuesTable := findNamespaceTables(reader, d, s)
	if namespaceTable == nil || valuesTable == nil {
		return
	}
	ns = matter.NewNamespace(namespaceTable.Element)
	ns.ID, ns.Name, err = readNamespaceIDAndName(reader, namespaceTable)
	if err != nil {
		return
	}
	for row := range valuesTable.ContentRows() {
		st := matter.NewSemanticTag(ns, row)
		st.ID, err = valuesTable.ReadID(reader, row, matter.TableColumnID)
		if err != nil {
			return
		}
		if !st.ID.Valid() {
			continue
		}
		st.Name, err = valuesTable.ReadString(reader, row, matter.TableColumnName)
		if err != nil {
			return
		}
		if !text.IsAlphanumeric(st.Name) {
			slog.Warn("Semantic tag name is not alphanumeric", slog.String("name", st.Name), log.Path("source", row))
		}
		if text.HasCaseInsensitivePrefix(st.Name, "Reserved") {
			slog.Debug("Skipping reserved semantic tag", slog.String("name", st.Name))
			continue
		}
		st.Description, _ = valuesTable.ReadString(reader, row, matter.TableColumnSummary)
		ns.SemanticTags = append(ns.SemanticTags, st)
	}
	return
}

// namespaceNameForAnchor returns the name of the namespace whose section has the anchor anchorID, in any library of the spec, or "" if no namespace section has that anchor.
func (library *Library) namespaceNameForAnchor(anchorID string) (name string) {
	if library.Spec == nil {
		return
	}
	// The namespace is usually in another library, which may not have indexed its anchors yet, so look at the namespace sections themselves.
	for _, l := range library.Spec.Libraries {
		var found bool
		parse.Search(l.Root, l, l.Root, l.Children(l.Root), func(doc *asciidoc.Document, section *asciidoc.Section, parent asciidoc.ParentElement, index int) parse.SearchShould {
			if l.SectionType(section) != matter.SectionNamespace {
				return parse.SearchShouldContinue
			}
			id, _ := l.getAnchorElements(doc, section, nil)
			if len(id) == 0 || l.elementIdentifier(l, parent, section, id) != anchorID {
				return parse.SearchShouldSkip
			}
			found = true
			namespaceTable, _ := findNamespaceTables(l, doc, section)
			if namespaceTable != nil {
				// toNamespace reports any error in this table when it parses the namespace.
				if _, n, err := readNamespaceIDAndName(l, namespaceTable); err == nil {
					name = n
				}
			}
			return parse.SearchShouldStop
		})
		if found {
			return
		}
	}
	return
}

func validateNamespaces(spec *Specification) {
	iu := make(idUniqueness[*matter.Namespace])
	nu := make(nameUniqueness[*matter.Namespace])
	for _, ns := range spec.Namespaces {
		iu.check(spec, ns.ID, ns)
		nu.check(spec, ns)
		stiu := make(idUniqueness[*matter.SemanticTag])
		stnu := make(nameUniqueness[*matter.SemanticTag])
		for _, tag := range ns.SemanticTags {
			stiu.check(spec, tag.ID, tag)
			stnu.check(spec, tag)
		}
	}
}

type tagFinder struct {
	entityFinderCommon

	namespace *matter.Namespace
}

func newTagFinder(namespace *matter.Namespace, inner entityFinder) *tagFinder {
	return &tagFinder{entityFinderCommon: entityFinderCommon{inner: inner}, namespace: namespace}
}

func (tf *tagFinder) findEntityByIdentifier(identifier string, source log.Source) types.Entity {
	for _, c := range tf.namespace.SemanticTags {
		if c.Name == identifier && c != tf.identity {
			return c
		}
	}
	if tf.inner != nil {
		return tf.inner.findEntityByIdentifier(identifier, source)
	}
	return nil
}

func (tf *tagFinder) suggestIdentifiers(identifier string, suggestions map[types.Entity]int) {
	suggest.PossibleEntities(identifier, suggestions, func(yield func(string, types.Entity) bool) {
		for _, t := range tf.namespace.SemanticTags {

			if t == tf.identity {
				continue
			}
			if !yield(t.Name, t) {
				return
			}

		}
	})
	if tf.inner != nil {
		tf.inner.suggestIdentifiers(identifier, suggestions)
	}
}

func findTagRequirementNamespace(spec *Specification, ref matter.EntityReference, requirement *matter.TagRequirement, entityFinder entityFinder) (namespace *matter.Namespace) {
	if ref.XRef != nil {
		library, ok := spec.libraryIndex[ref.XRef.Document()]
		if !ok {
		} else {
			referenceID, label := referenceInfo(library, ref.XRef)
			entity := entityFinder.findEntityByReference(referenceID, label, ref.XRef)
			switch entity := entity.(type) {
			case *matter.Namespace:
				namespace = entity
			case nil:
			default:
				slog.Error("Tag Requirement links to non-namespace", log.Path("source", ref.XRef))
			}
		}
	}
	if namespace == nil && ref.ID.Valid() {
		for _, ns := range spec.Namespaces {
			if ns.ID.Equals(ref.ID) {
				namespace = ns
				break
			}
		}
	}
	if namespace == nil && ref.Name != "" {
		for _, ns := range spec.Namespaces {
			if ns.Name == ref.Name {
				namespace = ns
				slog.Warn("linking tag requirement namespace by name since namespace ID was not recognized",
					slog.String("namespaceId", ref.ID.HexString()),
					slog.String("namespaceName", ref.Name),
					log.Path("source", requirement))
				break
			}
		}
	}
	if namespace != nil {
		if ref.ID.Valid() && !namespace.ID.Equals(ref.ID) {
			spec.addError(&NamespaceIDMismatchTagRequirementError{Namespace: namespace, Requirement: requirement})
		}
		if ref.Name != "" && ref.Name != namespace.Name {
			spec.addError(&NamespaceNameMismatchTagRequirementError{Namespace: namespace, Requirement: requirement})
		}
	}
	return
}

func findTagRequirementTag(spec *Specification, namespace *matter.Namespace, ref matter.EntityReference, requirement *matter.TagRequirement, entityFinder entityFinder) (tag *matter.SemanticTag) {
	if ref.XRef != nil {
		library, ok := spec.libraryIndex[ref.XRef.Document()]
		if !ok {
		} else {
			referenceID, label := referenceInfo(library, ref.XRef)
			entity := entityFinder.findEntityByReference(referenceID, label, ref.XRef)
			switch entity := entity.(type) {
			case *matter.SemanticTag:
				tag = entity
			case nil:
			default:
				slog.Error("Tag Requirement links to non-semantic-tag", log.Path("source", ref.XRef))
			}
		}
	}
	if tag == nil && ref.ID.Valid() {
		for _, t := range namespace.SemanticTags {
			if t.ID.Equals(ref.ID) {
				tag = t
				break
			}
		}
	}
	if tag == nil && ref.Name != "" {
		for _, t := range namespace.SemanticTags {
			if t.Name == ref.Name {
				tag = t
				slog.Warn("linking tag requirement tag by name since tag ID was not recognized",
					slog.String("tagId", t.ID.HexString()),
					slog.String("tagName", t.Name),
					log.Path("source", requirement))
				break
			}
		}
	}

	if tag != nil {
		if ref.ID.Valid() && !tag.ID.Equals(ref.ID) {
			spec.addError(&TagIDMismatchTagRequirementError{SemanticTag: tag, Requirement: requirement})
		}
		if tag.Name != ref.Name {
			spec.addError(&TagNameMismatchTagRequirementError{SemanticTag: tag, Requirement: requirement})
		}
		inNamespace := false
		for _, t := range namespace.SemanticTags {
			if t == tag {
				inNamespace = true
				break
			}
		}
		if !inNamespace {
			spec.addError(&NamespaceNameMismatchTagRequirementError{Namespace: namespace, Requirement: requirement})
		}
		return
	}

	return
}
