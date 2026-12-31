package sentence

import "github.com/wdantuma/signalk-server-go/converter/base"

func NewVWT() *SentenceBase {
	s := NewSentenceBase("VWT")

	s.Fields = append(s.Fields,
		base.Field{
			Node:   "environment.wind.angleTrueWater",
			Filter: contains("TrueAngle", "TrueDirectionBow"),
			Value:  bowAngle("TrueAngle", "TrueDirectionBow"),
		},
		base.Field{
			Node:   "environment.wind.speedTrue",
			Filter: containsAny("SpeedMPS", "SpeedKnots", "SpeedKPH"),
			Value:  windSpeedValue,
		},
	)

	return s
}
