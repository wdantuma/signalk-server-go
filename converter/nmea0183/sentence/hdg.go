package sentence

import (
	"github.com/adrianmo/go-nmea"
	"github.com/wdantuma/signalk-server-go/converter/base"
)

// signed returns the value of a field with an E (positive) or W (negative)
// direction field
func signed(fields base.InputFields, key string, directionKey string) float64 {
	if fields[directionKey] == nmea.West {
		return -Float64Value(fields[key])
	}
	return Float64Value(fields[key])
}

func NewHDG() *SentenceBase {
	s := NewSentenceBase("HDG")

	hasDeviation := contains("Deviation", "DeviationDirection")
	hasVariation := contains("Variation", "VariationDirection")
	hasHeading := contains("Heading")

	magnetic := func(fields base.InputFields) float64 {
		if hasDeviation(fields) {
			return Float64Value(fields["Heading"]) + signed(fields, "Deviation", "DeviationDirection")
		}
		return Float64Value(fields["Heading"])
	}

	s.Fields = append(s.Fields,
		base.Field{
			Node:   "navigation.headingMagnetic",
			Filter: hasHeading,
			Value: func(fields base.InputFields) interface{} {
				return radians(normalizeHeading(magnetic(fields)))
			},
		},
		base.Field{
			// without deviation this is the same as the magnetic heading
			Node: "navigation.headingCompass",
			Filter: func(fields base.InputFields) bool {
				return hasHeading(fields) && hasDeviation(fields)
			},
			Value: converted("Heading", radians),
		},
		base.Field{
			Node: "navigation.headingTrue",
			Filter: func(fields base.InputFields) bool {
				return hasHeading(fields) && hasVariation(fields)
			},
			Value: func(fields base.InputFields) interface{} {
				return radians(normalizeHeading(magnetic(fields) + signed(fields, "Variation", "VariationDirection")))
			},
		},
		base.Field{
			Node:   "navigation.magneticVariation",
			Filter: hasVariation,
			Value: func(fields base.InputFields) interface{} {
				return radians(signed(fields, "Variation", "VariationDirection"))
			},
		},
		base.Field{
			Node:   "navigation.magneticDeviation",
			Filter: hasDeviation,
			Value: func(fields base.InputFields) interface{} {
				return radians(signed(fields, "Deviation", "DeviationDirection"))
			},
		},
	)

	return s
}
