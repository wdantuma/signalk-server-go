package sentence

import (
	"github.com/adrianmo/go-nmea"
	"github.com/wdantuma/signalk-server-go/converter/base"
)

var gnssSystems = []string{"GPS", "GLONASS", "Galileo", "BeiDou", "QZSS"}

var gnssModeMapping = map[string]string{
	nmea.AutonomousGNS:        "Autonomous",
	nmea.DifferentialGNS:      "Differential",
	nmea.EstimatedGNS:         "Estimated",
	nmea.FloatRTKGNS:          "RTK Float",
	nmea.ManualGNS:            "Manual",
	nmea.NoFixGNS:             "No Valid Fix",
	nmea.PreciseGNS:           "Precise",
	nmea.RealTimeKinematicGNS: "RTK Integer",
	nmea.SimulatorGNS:         "Simulator",
}

var gnssStatusMapping = map[string]string{
	nmea.NavStatusSafe:     "Safe",
	nmea.NavStatusCaution:  "Caution",
	nmea.NavStatusUnsafe:   "Unsafe",
	nmea.NavStatusNotValid: "Not Valid",
}

func NewGNS() *SentenceBase {
	s := NewSentenceBase("GNS")

	s.Fields = append(s.Fields,
		base.Field{
			Node:   "navigation.position",
			Filter: contains("Latitude", "Longitude"),
			Value:  positionValue,
		},
		base.Field{
			Node:   "navigation.gnss.methodQuality",
			Filter: contains("Mode"),
			Value: func(fields base.InputFields) interface{} {
				quality := make(map[string]interface{})
				modes, _ := fields["Mode"].([]string)
				for i, mode := range modes {
					if i < len(gnssSystems) {
						quality[gnssSystems[i]] = gnssModeMapping[mode]
					}
				}
				return quality
			},
		},
		base.Field{
			Node:   "navigation.gnss.satellites",
			Source: "SVs",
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
			Source: "Age",
		},
		base.Field{
			Node:   "navigation.gnss.differentialReference",
			Source: "Station",
		},
		base.Field{
			Node:   "navigation.gnss.status",
			Filter: contains("NavStatus"),
			Value: func(fields base.InputFields) interface{} {
				return gnssStatusMapping[StringValue(fields["NavStatus"])]
			},
		},
	)

	return s
}
