package sentence

import (
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/adrianmo/go-nmea"
	"github.com/wdantuma/signalk-server-go/converter/base"
)

// Seatalk datagrams, see http://www.thomasknauf.de/rap/seatalk2.htm
//
// data[0] is the command, the low nibble of data[1] is the number of bytes
// after the first three.

// seatalkState has values that are spread over multiple datagrams
type seatalkState struct {
	latitude  *float64
	longitude *float64
	time      *time.Duration
	date      *time.Time
}

type seatalkDecoder func(data []int, state *seatalkState, fields base.InputFields)

func seatalkWord(data []int, i int) float64 {
	return float64(data[i] | data[i+1]<<8)
}

func seatalkSigned(value int) float64 {
	return float64(int8(value))
}

func seatalkHeading(u int, vw int) float64 {
	return radians(float64((u&0x3)*90 + (vw&0x3f)*2 + (u>>2)&0x1 + (u>>3)&0x1))
}

func seatalkCoordinate(data []int, negative bool) *float64 {
	value := float64(data[2]) + float64((data[3]|data[4]<<8)&0x7fff)/100/60
	if negative {
		value = -value
	}
	return &value
}

func (state *seatalkState) addPosition(fields base.InputFields) {
	if state.latitude != nil && state.longitude != nil {
		fields["Latitude"] = *state.latitude
		fields["Longitude"] = *state.longitude
	}
}

func (state *seatalkState) addDateTime(fields base.InputFields) {
	if state.date != nil && state.time != nil {
		fields["DateTime"] = formatTime(state.date.Add(*state.time))
	}
}

var seatalkDecoders = map[int]seatalkDecoder{
	0x00: func(data []int, _ *seatalkState, fields base.InputFields) {
		fields["DepthBelowTransducer"] = float64(data[3]|(data[4]&0x7f)<<8) / 10 * metersPerFoot
	},
	0x10: func(data []int, _ *seatalkState, fields base.InputFields) {
		fields["WindAngleApparent"] = radians(normalizeAngle(float64(data[2]<<8|data[3]) / 2))
	},
	0x11: func(data []int, _ *seatalkState, fields base.InputFields) {
		fields["WindSpeedApparent"] = fromKnots(float64(data[2]&0x7f) + float64(data[3]&0x0f)/10)
	},
	0x20: func(data []int, _ *seatalkState, fields base.InputFields) {
		fields["SpeedThroughWater"] = fromKnots(seatalkWord(data, 2) / 10)
	},
	0x21: func(data []int, _ *seatalkState, fields base.InputFields) {
		fields["TripLog"] = fromNauticalMiles((seatalkWord(data, 2) + float64(data[4]&0x0f)*65536) / 100)
	},
	0x22: func(data []int, _ *seatalkState, fields base.InputFields) {
		fields["Log"] = fromNauticalMiles(seatalkWord(data, 2) / 10)
	},
	0x25: func(data []int, _ *seatalkState, fields base.InputFields) {
		fields["Log"] = fromNauticalMiles((seatalkWord(data, 2) + float64(data[1]>>4)*65536) / 10)
		fields["TripLog"] = fromNauticalMiles((seatalkWord(data, 4) + float64(data[6]&0x0f)*65536) / 100)
	},
	0x26: func(data []int, _ *seatalkState, fields base.InputFields) {
		flags := data[6] >> 4
		if flags&0x4 != 0 {
			fields["SpeedThroughWater"] = fromKnots(seatalkWord(data, 2) / 100)
		}
		if flags&0x8 == 0 {
			fields["AverageSpeedThroughWater"] = fromKnots(seatalkWord(data, 4) / 100)
		}
	},
	0x27: func(data []int, _ *seatalkState, fields base.InputFields) {
		fields["WaterTemperature"] = kelvin((seatalkWord(data, 2) - 100) / 10)
	},
	0x50: func(data []int, state *seatalkState, fields base.InputFields) {
		state.latitude = seatalkCoordinate(data, data[4]&0x80 != 0) // set for south
		state.addPosition(fields)
	},
	0x51: func(data []int, state *seatalkState, fields base.InputFields) {
		state.longitude = seatalkCoordinate(data, data[4]&0x80 == 0) // set for east
		state.addPosition(fields)
	},
	0x52: func(data []int, _ *seatalkState, fields base.InputFields) {
		fields["SpeedOverGround"] = fromKnots(seatalkWord(data, 2) / 10)
	},
	0x53: func(data []int, _ *seatalkState, fields base.InputFields) {
		u := data[1] >> 4
		fields["CourseOverGroundMagnetic"] = radians(float64((u&0x3)*90+(data[2]&0x3f)*2) + float64(u&0xc)/8)
	},
	0x54: func(data []int, state *seatalkState, fields base.InputFields) {
		seconds := (data[2]&0x0f)<<4 | data[1]>>4
		time := time.Duration(data[3])*time.Hour + time.Duration(data[2]>>2)*time.Minute + time.Duration(seconds&0x3f)*time.Second
		state.time = &time
		state.addDateTime(fields)
	},
	0x56: func(data []int, state *seatalkState, fields base.InputFields) {
		date := time.Date(2000+data[3], time.Month(data[1]>>4), data[2], 0, 0, 0, 0, time.UTC)
		state.date = &date
		state.addDateTime(fields)
	},
	0x57: func(data []int, _ *seatalkState, fields base.InputFields) {
		satellites := data[1] >> 4
		fields["Satellites"] = satellites
		if satellites != 1 { // the dilution has no meaning with one satellite
			fields["HorizontalDilution"] = float64(data[2])
		}
	},
	0x82: func(data []int, _ *seatalkState, fields base.InputFields) {
		xx, yy, zz := data[2], data[4], data[6]
		name := strings.Trim(string([]byte{
			byte(0x30 + xx&0x3f),
			byte(0x30 + (yy&0x0f)<<2 + xx>>6),
			byte(0x30 + (zz&0x03)<<4 + yy>>4),
			byte(0x30 + zz>>2),
		}), "0") // 0 is an empty character
		if name != "" {
			fields["WaypointID"] = name
		}
	},
	0x84: func(data []int, _ *seatalkState, fields base.InputFields) {
		fields["HeadingMagnetic"] = seatalkHeading(data[1]>>4, data[2])
		fields["TargetHeadingMagnetic"] = radians(float64(data[2]>>6*90) + float64(data[3])/2)
		fields["RudderAngle"] = radians(seatalkSigned(data[6]))
		switch mode := data[4] & 0x0f; {
		case mode&0x8 != 0:
			fields["AutopilotState"] = "route"
		case mode&0x4 != 0:
			fields["AutopilotState"] = "wind"
		case mode&0x2 != 0:
			fields["AutopilotState"] = "auto"
		default:
			fields["AutopilotState"] = "standby"
		}
	},
	0x85: func(data []int, _ *seatalkState, fields base.InputFields) {
		direction, flags := data[6]>>4, data[6]&0x0f
		if flags&0x1 != 0 {
			xte := fromNauticalMiles(float64(data[2]<<4|data[1]>>4) / 100)
			if direction&0x4 != 0 { // steer to starboard
				xte = -xte
			}
			fields["CrossTrackError"] = xte
		}
		if flags&0x2 != 0 {
			bearing := radians(float64((data[3]&0x3)*90) + float64((data[4]&0x0f)<<4|data[3]>>4)/2)
			if data[3]&0x8 != 0 {
				fields["BearingToDestinationTrue"] = bearing
			} else {
				fields["BearingToDestinationMagnetic"] = bearing
			}
		}
		if flags&0x4 != 0 {
			distance := float64(data[5]<<4 | data[4]>>4)
			if direction&0x1 != 0 {
				distance /= 100
			} else {
				distance /= 10
			}
			fields["DistanceToDestination"] = fromNauticalMiles(distance)
		}
	},
	0x99: func(data []int, _ *seatalkState, fields base.InputFields) {
		fields["MagneticVariation"] = -radians(seatalkSigned(data[2])) // positive is west
	},
	0x9c: func(data []int, _ *seatalkState, fields base.InputFields) {
		fields["HeadingMagnetic"] = seatalkHeading(data[1]>>4, data[2])
		fields["RudderAngle"] = radians(seatalkSigned(data[3]))
	},
}

// Number of bytes a decoder needs
var seatalkLength = map[int]int{
	0x00: 5, 0x10: 4, 0x11: 4, 0x20: 4, 0x21: 5, 0x22: 4, 0x25: 7, 0x26: 7, 0x27: 4, 0x50: 5, 0x51: 5,
	0x52: 4, 0x53: 3, 0x54: 4, 0x56: 4, 0x57: 3, 0x82: 8, 0x84: 9, 0x85: 9, 0x99: 3, 0x9c: 4,
}

func parseSeatalk(raw []string) ([]int, bool) {
	data := make([]int, 0, len(raw))
	for _, field := range raw {
		value, err := strconv.ParseUint(field, 16, 8)
		if err != nil {
			return nil, false
		}
		data = append(data, int(value))
	}
	if len(data) == 0 || len(data) < seatalkLength[data[0]] {
		return nil, false
	}
	return data, true
}

func newSeatalk(name string) *SentenceBase {
	s := NewSentenceBase(name)

	var mutex sync.Mutex
	states := make(map[string]*seatalkState)

	s.Decode = func(_ nmea.Sentence, source string, fields base.InputFields) bool {
		raw := rawFields(fields, 1)
		if strings.EqualFold(raw[0], "R") { // $PSMDST,R is a received datagram
			raw = raw[1:]
		}
		data, ok := parseSeatalk(raw)
		if !ok {
			return false
		}
		decode, ok := seatalkDecoders[data[0]]
		if !ok {
			return false
		}
		mutex.Lock()
		defer mutex.Unlock()
		state, ok := states[source]
		if !ok {
			state = &seatalkState{}
			states[source] = state
		}
		decode(data, state, fields)
		return true
	}

	s.Fields = append(s.Fields,
		base.Field{
			Node:   "environment.depth.belowTransducer",
			Source: "DepthBelowTransducer",
		},
		base.Field{
			Node:   "environment.wind.angleApparent",
			Source: "WindAngleApparent",
		},
		base.Field{
			Node:   "environment.wind.speedApparent",
			Source: "WindSpeedApparent",
		},
		base.Field{
			Node:   "environment.water.temperature",
			Source: "WaterTemperature",
		},
		base.Field{
			Node:   "navigation.speedThroughWater",
			Source: "SpeedThroughWater",
		},
		base.Field{
			Node:   "navigation.averageSpeedThroughWater",
			Source: "AverageSpeedThroughWater",
		},
		base.Field{
			Node:   "navigation.trip.log",
			Source: "TripLog",
		},
		base.Field{
			Node:   "navigation.log",
			Source: "Log",
		},
		base.Field{
			Node:   "navigation.position",
			Filter: contains("Latitude", "Longitude"),
			Value:  positionValue,
		},
		base.Field{
			Node:   "navigation.speedOverGround",
			Source: "SpeedOverGround",
		},
		base.Field{
			Node:   "navigation.courseOverGroundMagnetic",
			Source: "CourseOverGroundMagnetic",
		},
		base.Field{
			Node:   "navigation.datetime",
			Source: "DateTime",
		},
		base.Field{
			Node:   "navigation.gnss.satellites",
			Source: "Satellites",
		},
		base.Field{
			Node:   "navigation.gnss.horizontalDilution",
			Source: "HorizontalDilution",
		},
		base.Field{
			Node:   "navigation.headingMagnetic",
			Source: "HeadingMagnetic",
		},
		base.Field{
			Node:   "navigation.magneticVariation",
			Source: "MagneticVariation",
		},
		base.Field{
			Node:   "navigation.courseRhumbline.nextPoint.ID",
			Source: "WaypointID",
		},
		base.Field{
			Node:   "navigation.courseRhumbline.nextPoint.distance",
			Source: "DistanceToDestination",
		},
		base.Field{
			Node:   "navigation.courseRhumbline.crossTrackError",
			Source: "CrossTrackError",
		},
		base.Field{
			Node:   "navigation.courseRhumbline.bearingToDestinationTrue",
			Source: "BearingToDestinationTrue",
		},
		base.Field{
			Node:   "navigation.courseRhumbline.bearingToDestinationMagnetic",
			Source: "BearingToDestinationMagnetic",
		},
		base.Field{
			Node:   "steering.rudderAngle",
			Source: "RudderAngle",
		},
		base.Field{
			Node:   "steering.autopilot.target.headingMagnetic",
			Source: "TargetHeadingMagnetic",
		},
		base.Field{
			Node:   "steering.autopilot.state",
			Source: "AutopilotState",
		},
	)

	return s
}

// $STALK
func NewALK() *SentenceBase {
	return newSeatalk("ALK")
}

// $PSMDST
func NewPSMDST() *SentenceBase {
	return newSeatalk("SMDST")
}
