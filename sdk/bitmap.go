package sdk

import (
	"log/slog"

	"github.com/project-chip/alchemy/errata"
	"github.com/project-chip/alchemy/matter"
	"github.com/project-chip/alchemy/matter/conformance"
	"github.com/project-chip/alchemy/matter/types"
)

func (p *patch) applyErrataToBitmap(bitmap *matter.Bitmap, typeOverrides *errata.SDKTypes) {
	if typeOverrides != nil {
		override, ok := typeOverrides.Bitmaps[bitmap.Name]

		if ok && override != nil {
			p.applyBitmapOverride(bitmap, override)
		}
	}
}

func (p *patch) applyBitmapOverride(bitmap *matter.Bitmap, override *errata.SDKType) {
	if override == nil {
		return
	}
	if override.OverrideName != "" {
		bitmap.Name = override.OverrideName
	}
	if override.OverrideType != "" {
		bitmap.Type = types.ParseDataType(override.OverrideType, types.DataTypeRankScalar)
	}

	existingBits := make(map[string]struct{}, len(bitmap.Bits))
	for _, b := range bitmap.Bits {
		existingBits[p.bitName(bitmap, b)] = struct{}{}
	}

	for _, f := range override.Fields {
		if _, found := existingBits[f.Name]; found {
			for _, b := range bitmap.Bits {
				if p.bitName(bitmap, b) == f.Name {
					if f.OverrideName != "" {
						p.renameBit(bitmap, b, f.OverrideName)
					}
					if f.Conformance != "" {
						b.SetConformance(conformance.ParseConformance(f.Conformance))
					}
					break
				}
			}
		}
	}
	for _, f := range override.ExtraFields {
		if _, found := existingBits[f.Name]; !found {
			bit := f.Bit
			if bit == "" {
				bit = f.Value
			}
			var conf conformance.Set
			if f.Conformance != "" {
				conf = conformance.ParseConformance(f.Conformance)
			}
			if f.Code != "" || bitmap.Name == "Features" {
				code := f.Code
				if code == "" {
					code = f.Name
				}
				bitmap.AddBit(matter.NewFeature(nil, bit, f.Name, code, f.Description, conf))
			} else {
				bitmap.AddBit(matter.NewBitmapBit(nil, bitmap, bit, f.Name, f.Description, conf))
			}
		} else {
			slog.Warn("extra bitmap field already exists", slog.String("bitmap", bitmap.Name), slog.String("field", f.Name))
		}
	}

	if len(override.ExtraFields) > 0 {
		matter.SortBits(bitmap.Bits)
	}
}

// bitName is the name errata entries match a bit by: the name it is queued to take, if any, as if renames applied at once
func (p *patch) bitName(bitmap *matter.Bitmap, b matter.Bit) string {
	if name, ok := p.bitRenames[bitRef{bitmap: bitmap, bit: b.Bit()}]; ok {
		return name
	}
	return b.Name()
}

func (p *patch) renameBit(bitmap *matter.Bitmap, b matter.Bit, name string) {
	if p.bitRenames == nil {
		b.SetName(name)
		return
	}
	p.bitRenames[bitRef{bitmap: bitmap, bit: b.Bit()}] = name
}
