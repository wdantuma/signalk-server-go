package sentence

import "github.com/wdantuma/signalk-server-go/converter/base"

func NewBOD() *SentenceBase {
	s := NewSentenceBase("BOD")

	s.Fields = append(s.Fields,
		base.Field{
			Node:   "navigation.courseRhumbline.bearingTrackTrue",
			Filter: contains("BearingTrue"),
			Value:  converted("BearingTrue", radians),
		},
		base.Field{
			Node:   "navigation.courseRhumbline.bearingTrackMagnetic",
			Filter: contains("BearingMagnetic"),
			Value:  converted("BearingMagnetic", radians),
		},
		base.Field{
			Node:   "navigation.courseRhumbline.nextPoint.ID",
			Source: "DestinationWaypointID",
		},
		base.Field{
			Node:   "navigation.courseRhumbline.previousPoint.ID",
			Source: "OriginWaypointID",
		},
	)

	return s
}
