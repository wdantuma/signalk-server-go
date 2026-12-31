package sentence

import "github.com/wdantuma/signalk-server-go/converter/base"

// waypointFields are the fields of BWC (great circle) and BWR (rhumb line)
func waypointFields(course string) []base.Field {
	return []base.Field{
		{
			Node:   course + ".nextPoint.position",
			Filter: contains("Latitude", "Longitude"),
			Value:  positionValue,
		},
		{
			Node:   course + ".nextPoint.distance",
			Filter: contains("DistanceNauticalMiles"),
			Value:  converted("DistanceNauticalMiles", fromNauticalMiles),
		},
		{
			Node:   course + ".bearingTrackTrue",
			Filter: contains("BearingTrue"),
			Value:  converted("BearingTrue", radians),
		},
		{
			Node:   course + ".bearingTrackMagnetic",
			Filter: contains("BearingMagnetic"),
			Value:  converted("BearingMagnetic", radians),
		},
	}
}

func NewBWC() *SentenceBase {
	s := NewSentenceBase("BWC")

	s.Fields = append(s.Fields, waypointFields("navigation.courseGreatCircle")...)

	return s
}
