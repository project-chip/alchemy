package matter

import (
	"encoding/json"
	"slices"
	"strings"
	"unicode"

	"github.com/project-chip/alchemy/matter/types"
)

type Quality uint32

const (
	QualityNone              Quality = 0
	QualityNullable                  = 1 << (iota - 1)
	QualityNonVolatile               = 1 << (iota - 1)
	QualityFixed                     = 1 << (iota - 1)
	QualityScene                     = 1 << (iota - 1)
	QualityReportable                = 1 << (iota - 1)
	QualityChangedOmitted            = 1 << (iota - 1)
	QualityDiagnostics               = 1 << (iota - 1)
	QualitySingleton                 = 1 << (iota - 1)
	QualityLargeMessage              = 1 << (iota - 1)
	QualitySourceAttribution         = 1 << (iota - 1)
	QualityAtomicWrite               = 1 << (iota - 1)
	QualityQuieterReporting          = 1 << (iota - 1)

	QualityAll = QualityNullable | QualityNonVolatile | QualityFixed | QualityScene | QualityReportable | QualityChangedOmitted | QualityDiagnostics | QualitySingleton | QualityLargeMessage | QualitySourceAttribution | QualityAtomicWrite | QualityQuieterReporting
)

type QualityValue struct {
	quality Quality
	Invalid bool
	Text    string
}

var identifierQualities = map[rune]Quality{
	'X': QualityNullable,
	'N': QualityNonVolatile,
	'F': QualityFixed,
	'S': QualityScene,
	'P': QualityReportable,
	'C': QualityChangedOmitted,
	'K': QualityDiagnostics,
	'I': QualitySingleton,
	'L': QualityLargeMessage,
	'A': QualitySourceAttribution,
	'T': QualityAtomicWrite,
	'Q': QualityQuieterReporting,
}

var AllowedQualities = map[types.EntityType]Quality{
	types.EntityTypeAttribute:    QualitySourceAttribution | QualityChangedOmitted | QualityFixed | QualityNonVolatile | QualityQuieterReporting | QualityScene | QualityAtomicWrite | QualityNullable,
	types.EntityTypeCommand:      QualityLargeMessage,
	types.EntityTypeCommandField: QualitySourceAttribution | QualityChangedOmitted | QualityFixed | QualityNonVolatile | QualityQuieterReporting | QualityScene | QualityAtomicWrite | QualityNullable,
	types.EntityTypeStructField:  QualitySourceAttribution | QualityChangedOmitted | QualityFixed | QualityNonVolatile | QualityQuieterReporting | QualityScene | QualityAtomicWrite | QualityNullable,
	types.EntityTypeEvent:        QualitySourceAttribution,
	types.EntityTypeEventField:   QualitySourceAttribution | QualityChangedOmitted | QualityFixed | QualityNonVolatile | QualityQuieterReporting | QualityScene | QualityAtomicWrite | QualityNullable,
	types.EntityTypeCluster:      QualitySingleton | QualityDiagnostics,
}

var qualityIdentifiers map[Quality]rune

func init() {
	qualityIdentifiers = make(map[Quality]rune, len(identifierQualities))
	for i, q := range identifierQualities {
		qualityIdentifiers[q] = i
	}
}

func NewQualityValue(q Quality) QualityValue {
	return QualityValue{quality: q}
}

// ParseQuality parses quality identifiers, such as "F X", optionally separated by whitespace.
// If s contains any unknown characters, it returns an invalid QualityValue with no quality bits set.
func ParseQuality(s string) QualityValue {
	var q QualityValue
	for _, r := range s {
		if unicode.IsSpace(r) {
			continue
		}
		if qi, ok := identifierQualities[r]; ok {
			q.quality |= qi
		} else {
			return QualityValue{Invalid: true, Text: s}
		}
	}
	return q
}

func (q QualityValue) MarshalJSON() ([]byte, error) {
	return json.Marshal(q.quality)
}

func (q QualityValue) Is(o Quality) bool {
	return q.quality == o
}

func (q QualityValue) Has(o Quality) bool {
	return (q.quality & o) == o
}

func (q QualityValue) Clear(o Quality) QualityValue {
	return QualityValue{quality: q.quality &^ o, Invalid: q.Invalid, Text: q.Text}
}

func (q QualityValue) HasOnly(o Quality) bool {
	return q.Clear(o).quality == QualityNone
}

func (q QualityValue) Any(o Quality) bool {
	return (q.quality & o) != QualityNone
}

func (q QualityValue) IsEmpty() bool {
	return q.quality == QualityNone
}

func (q QualityValue) String() string {
	var qualities []rune
	for tq, i := range qualityIdentifiers {
		if (q.quality & tq) == tq {
			qualities = append(qualities, i)
		}
	}
	slices.Sort(qualities)
	var sb strings.Builder
	for _, r := range qualities {
		if sb.Len() > 0 {
			sb.WriteRune(' ')
		}
		sb.WriteRune(r)
	}
	return sb.String()
}

func (q *QualityValue) Inherit(oq Quality) {
	q.quality |= oq
}
