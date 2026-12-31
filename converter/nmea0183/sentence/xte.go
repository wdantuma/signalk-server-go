package sentence

import (
	"github.com/adrianmo/go-nmea"
	"github.com/wdantuma/signalk-server-go/converter/base"
)

func NewXTE() *SentenceBase {
	s := NewSentenceBase("XTE")

	s.Decode = func(_ nmea.Sentence, _ string, fields base.InputFields) bool {
		return fields["StatusGeneralWarning"] != nmea.StatusInvalid && fields["StatusLockWarning"] != nmea.StatusInvalid
	}

	s.Fields = append(s.Fields,
		base.Field{
			Node:   "navigation.courseRhumbline.crossTrackError",
			Filter: contains("CrossTrackErrorMagnitude", "DirectionToSteer", "CrossTrackUnits"),
			Value: func(fields base.InputFields) interface{} {
				return crossTrackError(toMeters(Float64Value(fields["CrossTrackErrorMagnitude"]), fields["CrossTrackUnits"]), fields["DirectionToSteer"])
			},
		},
	)

	return s
}
