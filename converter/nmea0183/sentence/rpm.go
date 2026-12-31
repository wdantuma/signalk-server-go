package sentence

import (
	"fmt"

	"github.com/adrianmo/go-nmea"
	"github.com/wdantuma/signalk-server-go/converter/base"
)

func NewRPM() *SentenceBase {
	s := NewSentenceBase("RPM")

	s.Fields = append(s.Fields,
		base.Field{
			NodeFunc: func(fields base.InputFields) string {
				if fields["Source"] == nmea.SourceShaftRPM {
					return fmt.Sprintf("propulsion.shaft_%v.revolutions", fields["EngineNumber"])
				}
				return fmt.Sprintf("propulsion.engine_%v.revolutions", fields["EngineNumber"])
			},
			Filter: func(fields base.InputFields) bool {
				return contains("Source", "EngineNumber")(fields) && (fields["Status"] == nmea.StatusInvalid || fields.Contains("SpeedRPM"))
			},
			Value: func(fields base.InputFields) interface{} {
				if fields["Status"] == nmea.StatusInvalid {
					return nil
				}
				return Float64Value(fields["SpeedRPM"]) / 60
			},
		},
	)

	return s
}
