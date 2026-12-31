package sentence

import "github.com/wdantuma/signalk-server-go/converter/base"

func NewVDR() *SentenceBase {
	s := NewSentenceBase("VDR")

	s.Fields = append(s.Fields,
		base.Field{
			Node:   "environment.current",
			Filter: containsAny("SetDegreesTrue", "SetDegreesMagnetic", "DriftKnots"),
			Value: func(fields base.InputFields) interface{} {
				current := map[string]interface{}{"setTrue": nil, "setMagnetic": nil, "drift": nil}
				if fields.Contains("SetDegreesTrue") {
					current["setTrue"] = radians(Float64Value(fields["SetDegreesTrue"]))
				}
				if fields.Contains("SetDegreesMagnetic") {
					current["setMagnetic"] = radians(Float64Value(fields["SetDegreesMagnetic"]))
				}
				if fields.Contains("DriftKnots") {
					current["drift"] = fromKnots(Float64Value(fields["DriftKnots"]))
				}
				return current
			},
		},
	)

	return s
}
