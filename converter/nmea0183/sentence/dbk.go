package sentence

import "github.com/wdantuma/signalk-server-go/converter/base"

func NewDBK() *SentenceBase {
	s := NewSentenceBase("DBK")

	s.Fields = append(s.Fields,
		base.Field{
			Node:   "environment.depth.belowKeel",
			Filter: containsAny("DepthMeters", "DepthFeet", "DepthFathoms"),
			Value:  depthValue,
		},
	)

	return s
}
