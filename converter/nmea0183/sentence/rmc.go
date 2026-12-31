package sentence

import (
	"time"

	"github.com/adrianmo/go-nmea"
	"github.com/wdantuma/signalk-server-go/converter/base"
)

func NewRMC() *SentenceBase {
	s := NewSentenceBase("RMC")

	// A void sentence clears the values, the time can still be used
	isVoid := func(fields base.InputFields) bool {
		return fields["Validity"] == nmea.InvalidRMC
	}
	filter := func(keys ...string) func(base.InputFields) bool {
		return func(fields base.InputFields) bool {
			return isVoid(fields) || contains(keys...)(fields)
		}
	}
	whenValid := func(value func(base.InputFields) interface{}) func(base.InputFields) interface{} {
		return func(fields base.InputFields) interface{} {
			if isVoid(fields) {
				return nil
			}
			return value(fields)
		}
	}
	dateTime := func(fields base.InputFields) time.Time {
		date, _ := fields["Date"].(nmea.Date)
		timeOfDay, _ := fields["Time"].(nmea.Time)
		century := 2000
		if date.YY >= 80 {
			century = 1900
		}
		return nmea.DateTime(century, date, timeOfDay)
	}

	s.Fields = append(s.Fields,
		base.Field{
			Node:   "navigation.position",
			Filter: filter("Latitude", "Longitude"),
			Value:  whenValid(positionValue),
		},
		base.Field{
			Node:   "navigation.courseOverGroundTrue",
			Filter: filter("Course"),
			Value:  whenValid(converted("Course", radians)),
		},
		base.Field{
			Node:   "navigation.speedOverGround",
			Filter: filter("Speed"),
			Value:  whenValid(converted("Speed", fromKnots)),
		},
		base.Field{
			Node:   "navigation.magneticVariation",
			Filter: filter("Variation"),
			Value:  whenValid(converted("Variation", radians)),
		},
		base.Field{
			Node: "navigation.magneticVariationAgeOfService",
			Filter: func(fields base.InputFields) bool {
				return !isVoid(fields) && contains("Variation", "Date", "Time")(fields)
			},
			Value: func(fields base.InputFields) interface{} {
				return dateTime(fields).Unix()
			},
		},
		base.Field{
			Node:   "navigation.datetime",
			Filter: contains("Date", "Time"),
			Value: func(fields base.InputFields) interface{} {
				return formatTime(dateTime(fields))
			},
		},
	)

	return s
}
