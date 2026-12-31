package sentence

import "github.com/wdantuma/signalk-server-go/converter/base"

// metersOrKnots returns a value function for a speed that is sent in both
// meters per second and knots
func metersOrKnots(metersKey string, knotsKey string) func(base.InputFields) interface{} {
	return func(fields base.InputFields) interface{} {
		if fields.Contains(metersKey) {
			return fields[metersKey]
		}
		return fromKnots(Float64Value(fields[knotsKey]))
	}
}

func NewMWD() *SentenceBase {
	s := NewSentenceBase("MWD")

	s.Fields = append(s.Fields,
		base.Field{
			Node:   "environment.wind.directionTrue",
			Filter: contains("WindDirectionTrue"),
			Value:  converted("WindDirectionTrue", radians),
		},
		base.Field{
			Node:   "environment.wind.directionMagnetic",
			Filter: contains("WindDirectionMagnetic"),
			Value:  converted("WindDirectionMagnetic", radians),
		},
		base.Field{
			Node:   "environment.wind.speedTrue",
			Filter: containsAny("WindSpeedMeters", "WindSpeedKnots"),
			Value:  metersOrKnots("WindSpeedMeters", "WindSpeedKnots"),
		},
	)

	return s
}
