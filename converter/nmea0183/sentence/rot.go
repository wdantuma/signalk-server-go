package sentence

import "github.com/wdantuma/signalk-server-go/converter/base"

func NewROT() *SentenceBase {
	s := NewSentenceBase("ROT")

	s.Fields = append(s.Fields,
		base.Field{
			Node: "navigation.rateOfTurn",
			Filter: func(fields base.InputFields) bool {
				return fields.Contains("RateOfTurn") && fields["Valid"] == true
			},
			Value: func(fields base.InputFields) interface{} {
				return radians(Float64Value(fields["RateOfTurn"])) / 60 // from degrees per minute
			},
		},
	)

	return s
}
