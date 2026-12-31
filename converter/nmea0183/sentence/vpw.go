package sentence

import "github.com/wdantuma/signalk-server-go/converter/base"

func NewVPW() *SentenceBase {
	s := NewSentenceBase("VPW")

	s.Fields = append(s.Fields,
		base.Field{
			Node:   "performance.velocityMadeGood",
			Filter: containsAny("SpeedMPS", "SpeedKnots"),
			Value:  metersOrKnots("SpeedMPS", "SpeedKnots"),
		},
	)

	return s
}
