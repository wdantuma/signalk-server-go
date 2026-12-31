package sentence

func NewBWR() *SentenceBase {
	s := NewSentenceBase("BWR")

	s.Fields = append(s.Fields, waypointFields("navigation.courseRhumbline")...)

	return s
}
