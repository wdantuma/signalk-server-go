package sentence

import (
	"github.com/adrianmo/go-nmea"
	"github.com/wdantuma/signalk-server-go/converter/base"
)

func NewTHS() *SentenceBase {
	s := NewSentenceBase("THS")

	s.Fields = append(s.Fields,
		base.Field{
			Node: "navigation.headingTrue",
			Filter: func(fields base.InputFields) bool {
				return fields.Contains("Heading") && fields["Status"] != nmea.InvalidTHS
			},
			Value: converted("Heading", radians),
		},
	)

	return s
}
