package sentence

import (
	"time"

	"github.com/adrianmo/go-nmea"
	"github.com/wdantuma/signalk-server-go/converter/base"
)

func NewZDA() *SentenceBase {
	s := NewSentenceBase("ZDA")

	s.Fields = append(s.Fields,
		base.Field{
			Node: "navigation.datetime",
			Filter: func(fields base.InputFields) bool {
				day, month, year := Int64Value(fields["Day"]), Int64Value(fields["Month"]), Int64Value(fields["Year"])
				return fields.Contains("Time") && day >= 1 && day <= 31 && month >= 1 && month <= 12 && year > 0
			},
			Value: func(fields base.InputFields) interface{} {
				t, _ := fields["Time"].(nmea.Time)
				year := int(Int64Value(fields["Year"]))
				if year < 80 {
					year += 2000
				} else if year < 100 {
					year += 1900
				}
				return formatTime(time.Date(year, time.Month(Int64Value(fields["Month"])), int(Int64Value(fields["Day"])),
					t.Hour, t.Minute, t.Second, t.Millisecond*int(time.Millisecond), time.UTC))
			},
		},
	)

	return s
}
