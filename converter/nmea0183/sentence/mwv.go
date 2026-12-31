package sentence

import (
	"github.com/adrianmo/go-nmea"
	"github.com/wdantuma/signalk-server-go/converter/base"
)

func NewMWV() *SentenceBase {
	s := NewSentenceBase("MWV")

	// An invalid measurement clears the values
	isValid := func(fields base.InputFields) bool {
		return fields["StatusValid"] == true
	}
	filter := func(reference string, key string) func(base.InputFields) bool {
		return func(fields base.InputFields) bool {
			return fields["Reference"] == reference && (!isValid(fields) || fields.Contains(key))
		}
	}
	speed := func(fields base.InputFields) interface{} {
		if !isValid(fields) {
			return nil
		}
		windSpeed := Float64Value(fields["WindSpeed"])
		switch fields["WindSpeedUnit"] {
		case nmea.UnitKnotsMWV:
			return fromKnots(windSpeed)
		case nmea.UnitKMHMWV:
			return fromKmh(windSpeed)
		case nmea.UnitSMilesHMWV:
			return fromMph(windSpeed)
		default: // Meter / second
			return windSpeed
		}
	}
	angle := func(fields base.InputFields) interface{} {
		if !isValid(fields) {
			return nil
		}
		return radians(normalizeAngle(Float64Value(fields["WindAngle"])))
	}

	s.Fields = append(s.Fields,
		base.Field{
			Node:   "environment.wind.speedApparent",
			Filter: filter(nmea.RelativeMWV, "WindSpeed"),
			Value:  speed,
		},
		base.Field{
			Node:   "environment.wind.speedTrue",
			Filter: filter(nmea.TheoreticalMWV, "WindSpeed"),
			Value:  speed,
		},
		base.Field{
			Node:   "environment.wind.angleApparent",
			Filter: filter(nmea.RelativeMWV, "WindAngle"),
			Value:  angle,
		},
		base.Field{
			Node:   "environment.wind.angleTrueWater",
			Filter: filter(nmea.TheoreticalMWV, "WindAngle"),
			Value:  angle,
		},
	)

	return s
}
