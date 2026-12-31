package sentence

import (
	"time"

	"github.com/wdantuma/signalk-server-go/converter/base"
)

type aisMeteoNumber struct {
	path    string
	start   int
	length  int
	signed  bool
	min     int
	max     int
	convert func(float64) float64
}

type aisMeteoEnum struct {
	path   string
	start  int
	length int
	names  []string
}

func tenth(v float64) float64 { return v / 10 }
func same(v float64) float64  { return v }

var aisTendency = []string{"steady", "decreasing", "increasing"}

// Meteorological and hydrographic data, IMO SN.1/Circ.289. Values outside of
// the range are not available.
var aisMeteoNumbers = []aisMeteoNumber{
	{"environment.wind.averageSpeed", 122, 7, false, 0, 126, fromKnots},
	{"environment.wind.gust", 129, 7, false, 0, 126, fromKnots},
	{"environment.wind.directionTrue", 136, 9, false, 0, 359, radians},
	{"environment.wind.gustDirectionTrue", 145, 9, false, 0, 359, radians},
	{"environment.outside.temperature", 154, 11, true, -600, 600, func(v float64) float64 { return kelvin(v / 10) }},
	{"environment.outside.relativeHumidity", 165, 7, false, 0, 100, ratio},
	{"environment.outside.dewPointTemperature", 172, 10, true, -200, 500, func(v float64) float64 { return kelvin(v / 10) }},
	{"environment.outside.pressure", 182, 9, false, 0, 400, func(v float64) float64 { return (v + 799) * 100 }},
	{"environment.outside.horizontalVisibility", 194, 7, false, 0, 126, func(v float64) float64 { return fromNauticalMiles(v / 10) }},
	{"environment.water.level", 201, 12, false, 0, 4000, func(v float64) float64 { return (v - 1000) / 100 }},
	{"environment.water.current.drift", 215, 8, false, 0, 251, func(v float64) float64 { return fromKnots(v / 10) }},
	{"environment.water.current.set", 223, 9, false, 0, 359, radians},
	{"environment.water.waves.significantHeight", 276, 8, false, 0, 251, tenth},
	{"environment.water.waves.period", 284, 6, false, 0, 60, same},
	{"environment.water.waves.directionTrue", 290, 9, false, 0, 359, radians},
	{"environment.water.swell.height", 299, 8, false, 0, 251, tenth},
	{"environment.water.swell.period", 307, 6, false, 0, 60, same},
	{"environment.water.swell.directionTrue", 313, 9, false, 0, 359, radians},
	{"environment.water.temperature", 326, 10, true, -100, 500, func(v float64) float64 { return kelvin(v / 10) }},
	{"environment.water.salinity", 339, 9, false, 0, 501, func(v float64) float64 { return v / 10 / 1000 }},
}

var aisMeteoEnums = []aisMeteoEnum{
	{"environment.outside.pressureTendency", 191, 2, aisTendency},
	{"environment.water.levelTendency", 213, 2, aisTendency},
	{"environment.water.seaState", 322, 4, []string{
		"calm, 0-0.2 m/s",
		"light air, 0.3-1.5 m/s",
		"light breeze, 1.6-3.3 m/s",
		"gentle breeze, 3.4-5.4 m/s",
		"moderate breeze, 5.5-7.9 m/s",
		"fresh breeze, 8-10.7 m/s",
		"strong breeze, 10.8-13.8 m/s",
		"high wind, 13.9-17.1 m/s",
		"gale, 17.2-20.7 m/s",
		"strong gale, 20.8-24.4 m/s",
		"storm, 24.5-28.4 m/s",
		"violent storm, 28.5-32.6 m/s",
		"hurricane-force, ≥ 32.7 m/s",
	}},
	{"environment.outside.precipitation", 336, 3, []string{
		"reserved",
		"rain",
		"thunderstorm",
		"freezing rain",
		"mixed/ice",
		"snow",
		"reserved",
	}},
	{"environment.water.ice", 348, 2, []string{"no", "yes"}},
}

const (
	aisMeteoDate       = "environment.date"
	aisMeteoVisibility = "environment.outside.horizontalVisibility"
	aisMeteoOverRange  = "environment.outside.horizontalVisibility.overRange"
)

// The fields of a weather report have their path as key
var aisMeteoPaths = func() []string {
	paths := []string{aisMeteoDate, aisMeteoOverRange}
	for _, number := range aisMeteoNumbers {
		paths = append(paths, number.path)
	}
	for _, enum := range aisMeteoEnums {
		paths = append(paths, enum.path, enum.path+"Value")
	}
	return paths
}()

func addAisMeteo(bits aisBits, fields base.InputFields) {
	for _, number := range aisMeteoNumbers {
		value := int(bits.uint(number.start, number.length))
		if number.signed {
			value = bits.int(number.start, number.length)
		}
		if value >= number.min && value <= number.max {
			fields[number.path] = number.convert(float64(value))
		}
	}
	for _, enum := range aisMeteoEnums {
		value := bits.uint(enum.start, enum.length)
		if value < uint(len(enum.names)) {
			fields[enum.path] = enum.names[value]
			fields[enum.path+"Value"] = value
		}
	}
	if fields.Contains(aisMeteoVisibility) {
		fields[aisMeteoOverRange] = bits.uint(193, 1) == 1
	}
	day, hour, minute := int(bits.uint(106, 5)), int(bits.uint(111, 5)), int(bits.uint(116, 6))
	if day >= 1 && hour < 24 && minute < 60 {
		now := time.Now().UTC()
		fields[aisMeteoDate] = formatTime(time.Date(now.Year(), now.Month(), day, hour, minute, 0, 0, time.UTC))
	}
}
