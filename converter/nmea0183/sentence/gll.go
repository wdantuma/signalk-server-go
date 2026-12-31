package sentence

import (
	"github.com/adrianmo/go-nmea"
	"github.com/wdantuma/signalk-server-go/converter/base"
)

func NewGLL() *SentenceBase {
	s := NewSentenceBase("GLL")

	s.Fields = append(s.Fields,
		base.Field{
			Node: "navigation.position",
			Filter: func(fields base.InputFields) bool {
				return fields["Validity"] == nmea.InvalidGLL || (fields.Contains("Latitude") && fields.Contains("Longitude"))
			},
			Value: func(fields base.InputFields) interface{} {
				if fields["Validity"] == nmea.InvalidGLL {
					return nil // clears the previous position
				}
				return positionValue(fields)
			},
		},
	)

	return s
}
