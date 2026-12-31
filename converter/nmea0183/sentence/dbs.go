package sentence

import "github.com/wdantuma/signalk-server-go/converter/base"

func NewDBS() *SentenceBase {
	s := NewSentenceBase("DBS")

	s.Fields = append(s.Fields,
		base.Field{
			Node:   "environment.depth.belowSurface",
			Filter: containsAny("DepthMeters", "DepthFeet", "DepthFathoms"),
			Value:  depthValue,
		},
	)

	return s
}
