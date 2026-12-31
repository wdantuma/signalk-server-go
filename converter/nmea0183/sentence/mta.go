package sentence

import "github.com/wdantuma/signalk-server-go/converter/base"

func NewMTA() *SentenceBase {
	s := NewSentenceBase("MTA")

	s.Fields = append(s.Fields,
		base.Field{
			Node:   "environment.outside.temperature",
			Filter: contains("Temperature", "Unit"),
			Value:  converted("Temperature", kelvin),
		},
	)

	return s
}
