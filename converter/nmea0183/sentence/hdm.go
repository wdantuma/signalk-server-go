package sentence

import "github.com/wdantuma/signalk-server-go/converter/base"

func NewHDM() *SentenceBase {
	s := NewSentenceBase("HDM")

	s.Fields = append(s.Fields,
		base.Field{
			Node:   "navigation.headingMagnetic",
			Filter: contains("Heading"),
			Value:  converted("Heading", radians),
		},
	)

	return s
}
