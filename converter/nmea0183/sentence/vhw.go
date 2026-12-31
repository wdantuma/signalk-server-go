package sentence

import "github.com/wdantuma/signalk-server-go/converter/base"

func NewVHW() *SentenceBase {
	s := NewSentenceBase("VHW")

	s.Fields = append(s.Fields,
		base.Field{
			Node:   "navigation.headingTrue",
			Filter: contains("TrueHeading"),
			Value:  converted("TrueHeading", radians),
		},
		base.Field{
			Node:   "navigation.headingMagnetic",
			Filter: contains("MagneticHeading"),
			Value:  converted("MagneticHeading", radians),
		},
		base.Field{
			Node:   "navigation.speedThroughWater",
			Filter: containsAny("SpeedThroughWaterKnots", "SpeedThroughWaterKPH"),
			Value: func(fields base.InputFields) interface{} {
				if fields.Contains("SpeedThroughWaterKnots") {
					return fromKnots(Float64Value(fields["SpeedThroughWaterKnots"]))
				}
				return fromKmh(Float64Value(fields["SpeedThroughWaterKPH"]))
			},
		},
	)

	return s
}
