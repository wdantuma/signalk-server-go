package sentence

import "github.com/wdantuma/signalk-server-go/converter/base"

func NewHDT() *SentenceBase {
	s := NewSentenceBase("HDT")

	s.Fields = append(s.Fields,
		base.Field{
			Node:   "navigation.headingTrue",
			Filter: contains("Heading"),
			Value:  converted("Heading", radians),
		},
	)

	return s
}
