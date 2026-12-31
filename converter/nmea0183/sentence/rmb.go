package sentence

import (
	"math"

	"github.com/adrianmo/go-nmea"
	"github.com/wdantuma/signalk-server-go/converter/base"
)

func NewRMB() *SentenceBase {
	s := NewSentenceBase("RMB")

	s.Decode = func(_ nmea.Sentence, _ string, fields base.InputFields) bool {
		return fields["DataStatus"] != nmea.DataStatusWarningSetRMB
	}

	s.Fields = append(s.Fields,
		base.Field{
			Node:   "navigation.courseRhumbline.nextPoint.position",
			Filter: contains("DestinationLatitude", "DestinationLongitude"),
			Value: func(fields base.InputFields) interface{} {
				return position(fields["DestinationLatitude"], fields["DestinationLongitude"])
			},
		},
		base.Field{
			Node:   "navigation.courseRhumbline.nextPoint.bearingTrue",
			Filter: contains("TrueBearingToDestination"),
			Value:  converted("TrueBearingToDestination", radians),
		},
		base.Field{
			Node:   "navigation.courseRhumbline.nextPoint.velocityMadeGood",
			Filter: contains("VelocityToDestinationKnots"),
			Value: func(fields base.InputFields) interface{} {
				return fromKnots(math.Max(0, Float64Value(fields["VelocityToDestinationKnots"])))
			},
		},
		base.Field{
			Node:   "navigation.courseRhumbline.nextPoint.distance",
			Filter: contains("RangeToDestinationNauticalMiles"),
			Value:  converted("RangeToDestinationNauticalMiles", fromNauticalMiles),
		},
		base.Field{
			Node:   "navigation.courseRhumbline.crossTrackError",
			Filter: contains("CrossTrackErrorNauticalMiles", "DirectionToSteer"),
			Value: func(fields base.InputFields) interface{} {
				return crossTrackError(fromNauticalMiles(Float64Value(fields["CrossTrackErrorNauticalMiles"])), fields["DirectionToSteer"])
			},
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
