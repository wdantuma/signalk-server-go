package sentence

import (
	"github.com/adrianmo/go-nmea"
	"github.com/wdantuma/signalk-server-go/converter/base"
)

// Only a single (or starboard) rudder is supported
func NewRSA() *SentenceBase {
	s := NewSentenceBase("RSA")

	s.Fields = append(s.Fields,
		base.Field{
			Node: "steering.rudderAngle",
			Filter: func(fields base.InputFields) bool {
				return fields.Contains("StarboardRudderAngle") && fields["StarboardRudderAngleStatus"] == nmea.StatusValid
			},
			Value: converted("StarboardRudderAngle", radians),
		},
	)

	return s
}
