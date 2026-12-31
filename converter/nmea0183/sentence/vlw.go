package sentence

import "github.com/wdantuma/signalk-server-go/converter/base"

func NewVLW() *SentenceBase {
	s := NewSentenceBase("VLW")

	s.Fields = append(s.Fields,
		base.Field{
			Node:   "navigation.log",
			Filter: contains("TotalInWater"),
			Value:  converted("TotalInWater", fromNauticalMiles),
		},
		base.Field{
			Node:   "navigation.trip.log",
			Filter: contains("SinceResetInWater"),
			Value:  converted("SinceResetInWater", fromNauticalMiles),
		},
	)

	return s
}
