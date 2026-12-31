package sentence

import (
	"strconv"

	"github.com/adrianmo/go-nmea"
	"github.com/wdantuma/signalk-server-go/converter/base"
)

func NewPNKEP() *SentenceBase {
	s := NewSentenceBase("NKEP")

	s.Decode = func(_ nmea.Sentence, _ string, fields base.InputFields) bool {
		raw := rawFields(fields, 5)
		number := func(i int) (float64, bool) {
			value, err := strconv.ParseFloat(raw[i], 64)
			return value, err == nil
		}
		switch raw[0] {
		case "01":
			if knots, ok := number(1); ok && raw[2] == nmea.SpeedKnots {
				fields["TargetSpeed"] = fromKnots(knots)
			} else if kmh, ok := number(3); ok && raw[4] == nmea.SpeedKilometerPerHour {
				fields["TargetSpeed"] = fromKmh(kmh)
			}
		case "02":
			if course, ok := number(1); ok {
				fields["TackMagnetic"] = radians(course)
			}
		case "03":
			if angle, ok := number(1); ok {
				fields["TargetAngle"] = radians(angle)
			}
		}
		return true
	}

	s.Fields = append(s.Fields,
		base.Field{
			Node:   "performance.targetSpeed",
			Source: "TargetSpeed",
		},
		base.Field{
			Node:   "performance.tackMagnetic",
			Source: "TackMagnetic",
		},
		base.Field{
			Node:   "performance.targetAngle",
			Source: "TargetAngle",
		},
	)

	return s
}
