package sentence

import (
	"github.com/adrianmo/go-nmea"
	"github.com/wdantuma/signalk-server-go/converter/base"
)

func isType(typeKey string, headingType string, key string) func(base.InputFields) bool {
	return func(fields base.InputFields) bool {
		return fields.Contains(key) && fields[typeKey] == headingType
	}
}

func arrivalNotification(key string, message string) func(base.InputFields) interface{} {
	return func(fields base.InputFields) interface{} {
		if fields[key] != nmea.WPStatusArrivalCircleEnteredA {
			return nil // clears the notification
		}
		return map[string]interface{}{
			"method":  []string{"sound", "visual"},
			"state":   "alarm",
			"message": message,
		}
	}
}

func NewAPB() *SentenceBase {
	s := NewSentenceBase("APB")

	s.Decode = func(_ nmea.Sentence, _ string, fields base.InputFields) bool {
		return fields["StatusGeneralWarning"] == nmea.StatusValid && fields["StatusLockWarning"] == nmea.StatusValid
	}

	s.Fields = append(s.Fields,
		base.Field{
			Node:   "navigation.courseRhumbline.crossTrackError",
			Filter: contains("CrossTrackErrorMagnitude", "DirectionToSteer", "CrossTrackUnits"),
			Value: func(fields base.InputFields) interface{} {
				return crossTrackError(toMeters(Float64Value(fields["CrossTrackErrorMagnitude"]), fields["CrossTrackUnits"]), fields["DirectionToSteer"])
			},
		},
	)

	for _, name := range []string{"True", "Magnetic"} {
		headingType := nmea.HeadingTrue
		if name == "Magnetic" {
			headingType = nmea.HeadingMagnetic
		}
		s.Fields = append(s.Fields,
			base.Field{
				Node:   "navigation.courseRhumbline.bearingTrack" + name,
				Filter: isType("BearingOriginToDestType", headingType, "BearingOriginToDest"),
				Value:  converted("BearingOriginToDest", radians),
			},
			base.Field{
				Node:   "navigation.courseRhumbline.bearingOriginToDestination" + name,
				Filter: isType("BearingOriginToDestType", headingType, "BearingOriginToDest"),
				Value:  converted("BearingOriginToDest", radians),
			},
			base.Field{
				Node:   "navigation.courseRhumbline.bearingToDestination" + name,
				Filter: isType("BearingPresentToDestType", headingType, "BearingPresentToDest"),
				Value:  converted("BearingPresentToDest", radians),
			},
			base.Field{
				Node:   "navigation.courseRhumbline.nextPoint.bearing" + name,
				Filter: isType("BearingPresentToDestType", headingType, "BearingPresentToDest"),
				Value:  converted("BearingPresentToDest", radians),
			},
			base.Field{
				Node:   "steering.autopilot.target.heading" + name,
				Filter: isType("HeadingType", headingType, "Heading"),
				Value:  converted("Heading", radians),
			},
		)
	}

	s.Fields = append(s.Fields,
		base.Field{
			Node:   "navigation.courseRhumbline.nextPoint.ID",
			Source: "DestinationWaypointID",
		},
		base.Field{
			Node:   "notifications.arrivalCircleEntered",
			Filter: contains("StatusArrivalCircleEntered"),
			Value:  arrivalNotification("StatusArrivalCircleEntered", "WP arrival circle entered!"),
		},
		base.Field{
			Node:   "notifications.perpendicularPassed",
			Filter: contains("StatusPerpendicularPassed"),
			Value:  arrivalNotification("StatusPerpendicularPassed", "Perpendicular passed!"),
		},
	)

	return s
}
