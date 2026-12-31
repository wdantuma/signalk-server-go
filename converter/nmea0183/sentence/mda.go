package sentence

import "github.com/wdantuma/signalk-server-go/converter/base"

func NewMDA() *SentenceBase {
	s := NewSentenceBase("MDA")

	s.Fields = append(s.Fields,
		base.Field{
			Node:   "environment.outside.pressure",
			Filter: containsAny("PressureBar", "PressureInch"),
			Value: func(fields base.InputFields) interface{} {
				if fields.Contains("PressureBar") {
					return Float64Value(fields["PressureBar"]) * 100000
				}
				return Float64Value(fields["PressureInch"]) * 3386.3886666667
			},
		},
		base.Field{
			Node:   "environment.outside.temperature",
			Filter: contains("AirTemp"),
			Value:  converted("AirTemp", kelvin),
		},
		base.Field{
			Node:   "environment.water.temperature",
			Filter: contains("WaterTemp"),
			Value:  converted("WaterTemp", kelvin),
		},
		base.Field{
			Node:   "environment.outside.humidity",
			Filter: contains("RelativeHum"),
			Value:  converted("RelativeHum", ratio),
		},
		base.Field{
			Node:   "environment.outside.humidityAbsolute",
			Filter: contains("AbsoluteHum"),
			Value:  converted("AbsoluteHum", ratio),
		},
		base.Field{
			Node:   "environment.outside.dewPointTemperature",
			Filter: contains("DewPoint"),
			Value:  converted("DewPoint", kelvin),
		},
		base.Field{
			Node:   "environment.wind.directionTrue",
			Filter: contains("WindDirectionTrue"),
			Value:  converted("WindDirectionTrue", radians),
		},
		base.Field{
			Node:   "environment.wind.directionMagnetic",
			Filter: contains("WindDirectionMagnetic"),
			Value:  converted("WindDirectionMagnetic", radians),
		},
		base.Field{
			Node:   "environment.wind.speedOverGround",
			Filter: containsAny("WindSpeedMeters", "WindSpeedKnots"),
			Value:  metersOrKnots("WindSpeedMeters", "WindSpeedKnots"),
		},
	)

	return s
}
