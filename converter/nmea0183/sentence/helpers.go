package sentence

import (
	"math"
	"strings"
	"time"

	"github.com/adrianmo/go-nmea"
	"github.com/wdantuma/signalk-server-go/converter/base"
	"github.com/wdantuma/signalk-server-go/signalkserver/state"
)

const (
	metersPerNauticalMile = 1852.0
	metersPerStatuteMile  = 1609.344
	metersPerFoot         = 0.3048
	metersPerFathom       = 1.8288
	secondsPerHour        = 3600.0
)

func radians(degrees float64) float64  { return degrees * math.Pi / 180 }
func kelvin(celsius float64) float64   { return celsius + 273.15 }
func ratio(percentage float64) float64 { return percentage / 100 }
func fromNauticalMiles(v float64) float64 {
	return v * metersPerNauticalMile
}
func fromKnots(v float64) float64 {
	return v * metersPerNauticalMile / secondsPerHour
}
func fromKmh(v float64) float64 {
	return v * 1000 / secondsPerHour
}
func fromMph(v float64) float64 {
	return v * metersPerStatuteMile / secondsPerHour
}

// normalizeHeading returns an angle in degrees between 0 and 360
func normalizeHeading(degrees float64) float64 {
	degrees = math.Mod(degrees, 360)
	if degrees < 0 {
		degrees += 360
	}
	return degrees
}

// normalizeAngle returns an angle in degrees between -180 and 180, negative to port
func normalizeAngle(degrees float64) float64 {
	degrees = normalizeHeading(degrees)
	if degrees > 180 {
		degrees -= 360
	}
	return degrees
}

func toMeters(distance float64, unit interface{}) float64 {
	switch unit {
	case nmea.DistanceUnitNauticalMile:
		return distance * metersPerNauticalMile
	case nmea.DistanceUnitStatuteMile:
		return distance * metersPerStatuteMile
	case nmea.DistanceUnitMetre:
		return distance
	default: // kilometer
		return distance * 1000
	}
}

// contains returns a filter for sentences that have all of the given fields
func contains(keys ...string) func(base.InputFields) bool {
	return func(fields base.InputFields) bool {
		for _, key := range keys {
			if !fields.Contains(key) {
				return false
			}
		}
		return true
	}
}

// containsAny returns a filter for sentences that have one of the given fields
func containsAny(keys ...string) func(base.InputFields) bool {
	return func(fields base.InputFields) bool {
		for _, key := range keys {
			if fields.Contains(key) {
				return true
			}
		}
		return false
	}
}

// converted returns a value function for a number field in another unit
func converted(key string, convert func(float64) float64) func(base.InputFields) interface{} {
	return func(fields base.InputFields) interface{} {
		return convert(Float64Value(fields[key]))
	}
}

func position(latitude interface{}, longitude interface{}) map[string]interface{} {
	pos := make(map[string]interface{})
	pos["longitude"] = longitude
	pos["latitude"] = latitude
	return pos
}

func positionValue(fields base.InputFields) interface{} {
	return position(fields["Latitude"], fields["Longitude"])
}

// depthValue prefers meters, some instruments only fill feet or fathoms
func depthValue(fields base.InputFields) interface{} {
	if fields.Contains("DepthMeters") {
		return fields["DepthMeters"]
	}
	if fields.Contains("DepthFeet") {
		return Float64Value(fields["DepthFeet"]) * metersPerFoot
	}
	return Float64Value(fields["DepthFathoms"]) * metersPerFathom
}

// crossTrackError is positive when steering to port
func crossTrackError(meters float64, directionToSteer interface{}) float64 {
	if directionToSteer == nmea.Left {
		return meters
	}
	return -meters
}

func formatTime(t time.Time) string {
	return t.UTC().Format(state.TIME_FORMAT)
}

// rawFields returns the undecoded fields of the sentence, with n fields at least
func rawFields(fields base.InputFields, n int) []string {
	raw := []string{}
	if s, ok := fields["BaseSentence"].(nmea.BaseSentence); ok {
		for _, field := range s.Fields {
			raw = append(raw, strings.TrimSpace(field))
		}
	}
	for len(raw) < n {
		raw = append(raw, "")
	}
	return raw
}
