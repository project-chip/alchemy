package spec

import (
	"log/slog"

	"github.com/project-chip/alchemy/asciidoc"
	"github.com/project-chip/alchemy/internal/log"
	"github.com/project-chip/alchemy/matter"
	"github.com/project-chip/alchemy/matter/types"
)

func parseQuality(s string, entityType types.EntityType, doc *asciidoc.Document, element asciidoc.Element) matter.QualityValue {

	q := matter.ParseQuality(s)
	if allowed, ok := matter.AllowedQualities[entityType]; ok {
		remnant := q.Clear(allowed)
		if !remnant.IsEmpty() && !remnant.Is(matter.QualityReportable) {
			// This is still in use in a bunch of places to support Zigbee, so we'll ignore it for now
			slog.Warn("Invalid quality on entity", slog.String("disallowed", remnant.String()), slog.String("entityType", entityType.String()), log.Path("source", NewSource(doc, element)))
			q.Invalid = true
			if q.Text == "" {
				q.Text = s
			}
		}
	}
	return q
}

func validateQuality(spec *Specification, entity types.Entity, quality matter.QualityValue) {
	if quality.Invalid {
		spec.addError(&InvalidQualityError{Quality: quality.Text, Source: entity})
	}
}
