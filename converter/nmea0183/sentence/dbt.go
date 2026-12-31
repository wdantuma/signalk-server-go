package sentence

import "github.com/wdantuma/signalk-server-go/converter/base"

func NewDBT() *SentenceBase {
	s := NewSentenceBase("DBT")

	s.Fields = append(s.Fields,
		base.Field{
			Node:   "environment.depth.belowTransducer",
			Filter: containsAny("DepthMeters", "DepthFeet", "DepthFathoms"),
			Value:  depthValue,
		},
	)

	return s
}
