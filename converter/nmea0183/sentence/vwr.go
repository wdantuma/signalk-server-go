package sentence

import (
	"github.com/adrianmo/go-nmea"
	"github.com/wdantuma/signalk-server-go/converter/base"
)

// bowAngle returns a value function for an angle left or right of the bow
func bowAngle(key string, directionKey string) func(base.InputFields) interface{} {
	return func(fields base.InputFields) interface{} {
		angle := radians(normalizeAngle(Float64Value(fields[key])))
		if fields[directionKey] == nmea.Left {
			return -angle
		}
		return angle
	}
}

func windSpeedValue(fields base.InputFields) interface{} {
	if fields.Contains("SpeedMPS") {
		return fields["SpeedMPS"]
	}
	if fields.Contains("SpeedKnots") {
		return fromKnots(Float64Value(fields["SpeedKnots"]))
	}
	return fromKmh(Float64Value(fields["SpeedKPH"]))
}

func NewVWR() *SentenceBase {
	s := NewSentenceBase("VWR")

	s.Fields = append(s.Fields,
		base.Field{
			Node:   "environment.wind.angleApparent",
			Filter: contains("MeasuredAngle", "MeasuredDirectionBow"),
			Value:  bowAngle("MeasuredAngle", "MeasuredDirectionBow"),
		},
		base.Field{
			Node:   "environment.wind.speedApparent",
			Filter: containsAny("SpeedMPS", "SpeedKnots", "SpeedKPH"),
			Value:  windSpeedValue,
		},
	)

	return s
}
