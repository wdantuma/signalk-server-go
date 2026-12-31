package sentence

import "github.com/wdantuma/signalk-server-go/converter/base"

func NewHSC() *SentenceBase {
	s := NewSentenceBase("HSC")

	s.Fields = append(s.Fields,
		base.Field{
			Node:   "steering.autopilot.target.headingTrue",
			Filter: contains("TrueHeading", "TrueHeadingType"),
			Value:  converted("TrueHeading", radians),
		},
		base.Field{
			Node:   "steering.autopilot.target.headingMagnetic",
			Filter: contains("MagneticHeading", "MagneticHeadingType"),
			Value:  converted("MagneticHeading", radians),
		},
	)

	return s
}
