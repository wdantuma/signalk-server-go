package sentence

import (
	"github.com/adrianmo/go-nmea"
	"github.com/wdantuma/signalk-server-go/converter/base"
)

// cruzProNumber decodes bytes that are sent as two letters each (A = 0 .. P =
// 15), least significant byte first.
func cruzProNumber(letters string) (float64, bool) {
	value := 0
	for i := 0; i+1 < len(letters); i += 2 {
		high, low := int(letters[i])-'A', int(letters[i+1])-'A'
		if high < 0 || high > 15 || low < 0 || low > 15 {
			return 0, false
		}
		value |= (high<<4 | low) << (i * 4)
	}
	return float64(value), true
}

// CruzPro engine gauges
func NewPBVE() *SentenceBase {
	s := NewSentenceBase("BVE")

	s.Decode = func(_ nmea.Sentence, _ string, fields base.InputFields) bool {
		data := rawFields(fields, 1)[0]
		if data == "" {
			return false
		}
		number := func(start int, length int) (float64, bool) {
			if len(data) < start+length {
				return 0, false
			}
			return cruzProNumber(data[start : start+length])
		}
		imperial := len(data) >= 17 && data[15:17] == "AA"

		switch data[0] {
		case 'B': // RH30/RH60/RH110 rpm and engine hours
			if rpm, ok := number(42, 4); ok {
				fields["Revolutions"] = rpm / 60
			}
			minutes, minutesOk := number(28, 2)
			hours, hoursOk := number(30, 4)
			if minutesOk && hoursOk {
				fields["RunTime"] = hours*3600 + minutes*60
			}
		case 'D': // OP30/OP60 oil pressure
			if pressure, ok := number(28, 4); ok {
				if imperial {
					fields["OilPressure"] = pressure * 6894.757 // psi
				} else {
					fields["OilPressure"] = pressure * 100000 // bar
				}
			}
		case 'E': // T30/T60 coolant temperature
			if temperature, ok := number(28, 4); ok {
				if imperial {
					temperature = (temperature - 32) * 5 / 9
				}
				fields["CoolantTemperature"] = kelvin(temperature)
			}
		}
		return true
	}

	s.Fields = append(s.Fields,
		base.Field{
			Node:   "propulsion.0.revolutions",
			Source: "Revolutions",
		},
		base.Field{
			Node:   "propulsion.0.runTime",
			Source: "RunTime",
		},
		base.Field{
			Node:   "propulsion.0.oilPressure",
			Source: "OilPressure",
		},
		base.Field{
			Node:   "propulsion.0.coolantTemperature",
			Source: "CoolantTemperature",
		},
	)

	return s
}
