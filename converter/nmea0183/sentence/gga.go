package sentence

import (
	"strconv"

	"github.com/adrianmo/go-nmea"
	"github.com/wdantuma/signalk-server-go/converter/base"
)

var fixQualityMapping = map[string]string{
	nmea.Invalid: "no GPS",
	nmea.GPS:     "GNSS Fix",
	nmea.DGPS:    "DGNSS fix",
	nmea.PPS:     "Precise GNSS",
	nmea.RTK:     "RTK fixed integer",
	nmea.FRTK:    "RTK float",
	nmea.EST:     "Estimated (DR) mode",
	"7":          "Manual input",
	"8":          "Simulator mode",
	"9":          "Error",
}

func NewGGA() *SentenceBase {
	s := NewSentenceBase("GGA")

	// Receivers may keep sending the last position without a fix
	s.Decode = func(_ nmea.Sentence, _ string, fields base.InputFields) bool {
		if fields["FixQuality"] == nmea.Invalid {
			fields["Latitude"] = nil
			fields["Longitude"] = nil
			fields["Altitude"] = nil
		}
		if quality, ok := fixQualityMapping[StringValue(fields["FixQuality"])]; ok {
			fields["MethodQuality"] = quality
		}
		if value, err := strconv.ParseFloat(StringValue(fields["DGPSAge"]), 64); err == nil {
			fields["DifferentialAge"] = value
		}
		if value, err := strconv.ParseInt(StringValue(fields["DGPSId"]), 10, 64); err == nil {
			fields["DifferentialReference"] = value
		}
		return true
	}

	s.Fields = append(s.Fields,
		base.Field{
			Node:   "navigation.position",
			Filter: contains("Latitude", "Longitude"),
			Value: func(fields base.InputFields) interface{} {
				if fields["Latitude"] == nil {
					return nil
				}
				return positionValue(fields)
			},
		},
		base.Field{
			Node:   "navigation.gnss.methodQuality",
			Source: "MethodQuality",
		},
		base.Field{
			Node:   "navigation.gnss.satellites",
			Source: "NumSatellites",
		},
		base.Field{
			Node:   "navigation.gnss.antennaAltitude",
			Source: "Altitude",
		},
		base.Field{
			Node:   "navigation.gnss.horizontalDilution",
			Source: "HDOP",
		},
		base.Field{
			Node:   "navigation.gnss.geoidalSeparation",
			Source: "Separation",
		},
		base.Field{
			Node:   "navigation.gnss.differentialAge",
			Source: "DifferentialAge",
		},
		base.Field{
			Node:   "navigation.gnss.differentialReference",
			Source: "DifferentialReference",
		},
	)

	return s
}
