package sentence

import "github.com/wdantuma/signalk-server-go/converter/base"

func NewVTG() *SentenceBase {
	s := NewSentenceBase("VTG")

	s.Fields = append(s.Fields,
		base.Field{
			Node:   "navigation.courseOverGroundMagnetic",
			Filter: contains("MagneticTrack"),
			Value:  converted("MagneticTrack", radians),
		},
		base.Field{
			Node:   "navigation.courseOverGroundTrue",
			Filter: contains("TrueTrack"),
			Value:  converted("TrueTrack", radians),
		},
		base.Field{
			Node:   "navigation.speedOverGround",
			Filter: containsAny("GroundSpeedKPH", "GroundSpeedKnots"),
			Value: func(fields base.InputFields) interface{} {
				if fields.Contains("GroundSpeedKPH") {
					return fromKmh(Float64Value(fields["GroundSpeedKPH"]))
				}
				return fromKnots(Float64Value(fields["GroundSpeedKnots"]))
			},
		},
	)

	return s
}
