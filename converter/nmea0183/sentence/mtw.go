package sentence

import "github.com/wdantuma/signalk-server-go/converter/base"

func NewMTW() *SentenceBase {
	s := NewSentenceBase("MTW")

	s.Fields = append(s.Fields,
		base.Field{
			Node:   "environment.water.temperature",
			Filter: contains("Temperature"),
			Value:  converted("Temperature", kelvin),
		},
	)

	return s
}
