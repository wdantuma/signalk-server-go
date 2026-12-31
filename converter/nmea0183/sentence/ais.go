package sentence

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/wdantuma/signalk-server-go/converter/base"
)

var navigationStateMapping = map[uint]string{
	0:  "motoring",
	1:  "anchored",
	2:  "not under command",
	3:  "restricted manouverability",
	4:  "constrained by draft",
	5:  "moored",
	6:  "aground",
	7:  "fishing",
	8:  "sailing",
	9:  "hazardous material high speed",
	10: "hazardous material wing in ground",
	14: "ais-sart",
	15: "default",
}

var specialManeuverMapping = map[uint]string{
	0: "not available",
	1: "not engaged",
	2: "engaged",
	3: "reserved",
}

// Number of bits a message needs, shorter messages are truncated
var aisLength = map[uint]int{
	1: 149, 2: 149, 3: 149, 4: 134, 5: 302, 8: 56, 9: 128, 11: 134, 18: 139, 19: 301, 21: 270, 24: 160, 27: 94,
}

const (
	aisCoastStation = "00" // MMSI prefixes
	aisSar          = "97"
	aisAuxiliary    = "98"
)

// aisBits has a bit in every byte
type aisBits []byte

func (b aisBits) uint(start int, length int) uint {
	var value uint
	for i := start; i < start+length; i++ {
		value <<= 1
		if i < len(b) {
			value |= uint(b[i])
		}
	}
	return value
}

func (b aisBits) int(start int, length int) int {
	value := int(b.uint(start, length))
	if value >= 1<<(length-1) {
		value -= 1 << length
	}
	return value
}

func (b aisBits) string(start int, length int) string {
	var value strings.Builder
	for i := start; i+6 <= start+length && i+6 <= len(b); i += 6 {
		c := byte(b.uint(i, 6))
		if c == 0 { // @ is the end of the text
			break
		}
		if c < 32 {
			c += 64
		}
		value.WriteByte(c)
	}
	return strings.TrimSpace(value.String())
}

// decodeAis adds the values of an AIS message (ITU-R M.1371) to the fields. A
// value that is explicitly not available is nil. It returns false if the
// message is not supported.
func decodeAis(bits aisBits, fields base.InputFields) bool {
	messageType := bits.uint(0, 6)
	length, ok := aisLength[messageType]
	if !ok || len(bits) < length {
		return false
	}
	mmsi := fmt.Sprintf("%09d", bits.uint(8, 30))
	fields["Mmsi"] = mmsi
	prefix := "vessels."
	if strings.HasPrefix(mmsi, aisSar) {
		prefix = "sar."
	}

	position := func(longitudeStart int, latitudeStart int) {
		addAisPosition(fields, float64(bits.int(longitudeStart, 28))/600000, float64(bits.int(latitudeStart, 27))/600000)
	}
	dimensions := func(start int) {
		addAisDimensions(fields, float64(bits.uint(start, 9)), float64(bits.uint(start+9, 9)), float64(bits.uint(start+18, 6)), float64(bits.uint(start+24, 6)))
	}
	text := func(key string, start int, length int) {
		if value := bits.string(start, length); value != "" {
			fields[key] = value
		}
	}
	shipType := func(start int) {
		id := bits.uint(start, 8)
		if name, ok := aisShipTypes[id]; ok {
			fields["ShipType"] = map[string]interface{}{"id": id, "name": name}
		}
	}
	// speed in 0.1 knots, course in 0.1 degrees
	movement := func(speedStart int, courseStart int) {
		addAisNumber(fields, "SpeedOverGround", bits.uint(speedStart, 10), 1022, func(v float64) float64 { return fromKnots(v / 10) })
		addAisNumber(fields, "CourseOverGround", bits.uint(courseStart, 12), 3599, func(v float64) float64 { return radians(v / 10) })
	}
	state := func(start int) {
		if state, ok := navigationStateMapping[bits.uint(start, 4)]; ok {
			fields["NavigationState"] = state
		}
	}

	switch messageType {
	case 1, 2, 3: // class A position report
		fields["Class"] = "A"
		state(38)
		// 127 and -127 are turning without a known rate, -128 is not available
		if rate := float64(bits.int(42, 8)); math.Abs(rate) < 127 {
			fields["RateOfTurn"] = math.Copysign(radians(math.Pow(rate/4.733, 2))/60, rate)
		}
		position(61, 89)
		movement(50, 116)
		addAisNumber(fields, "Heading", bits.uint(128, 9), 359, radians)
		fields["SpecialManeuver"] = specialManeuverMapping[bits.uint(143, 2)]
	case 4, 11: // base station report and UTC/date response
		// ships can send a response too
		if messageType == 4 || strings.HasPrefix(mmsi, aisCoastStation) {
			prefix = "shore.basestations."
			fields["Class"] = "BASE"
		}
		position(79, 107)
	case 5: // class A static and voyage data
		fields["Class"] = "A"
		if imo := bits.uint(40, 30); imo != 0 {
			fields["Imo"] = imo
		}
		text("CallSign", 70, 42)
		text("Name", 112, 120)
		shipType(232)
		dimensions(240)
		if eta, ok := aisEta(time.Now().UTC(), int(bits.uint(274, 4)), int(bits.uint(278, 5)), int(bits.uint(283, 5)), int(bits.uint(288, 6))); ok {
			fields["Eta"] = formatTime(eta)
		}
		if draft := bits.uint(294, 8); draft != 0 {
			fields["Draft"] = float64(draft) / 10
		}
		text("Destination", 302, 120)
	case 8: // binary broadcast
		return decodeAisBinary(bits, mmsi, fields)
	case 9: // search and rescue aircraft
		prefix = "aircraft."
		position(61, 89)
		addAisNumber(fields, "SpeedOverGround", bits.uint(50, 10), 1022, fromKnots)
		addAisNumber(fields, "CourseOverGround", bits.uint(116, 12), 3599, func(v float64) float64 { return radians(v / 10) })
	case 18, 19: // class B position report
		fields["Class"] = "B"
		position(57, 85)
		movement(46, 112)
		addAisNumber(fields, "Heading", bits.uint(124, 9), 359, radians)
		if messageType == 19 {
			text("Name", 143, 120)
			shipType(263)
			dimensions(271)
		}
	case 21: // aid to navigation
		prefix = "atons."
		fields["Class"] = "ATON"
		id := bits.uint(38, 5)
		if name, ok := aisAtonTypes[id]; ok {
			fields["AtonType"] = map[string]interface{}{"id": id, "name": name}
		}
		text("Name", 43, 120)
		position(164, 192)
		dimensions(219)
		fields["OffPosition"] = bits.uint(259, 1) == 1
		fields["Virtual"] = bits.uint(269, 1) == 1
	case 24: // class B static data
		switch bits.uint(38, 2) {
		case 0:
			text("Name", 40, 120)
		case 1:
			shipType(40)
			text("CallSign", 90, 42)
			if !strings.HasPrefix(mmsi, aisAuxiliary) { // has the MMSI of the mothership instead
				dimensions(132)
			}
		default:
			return false
		}
	case 27: // long range position report
		state(40)
		addAisPosition(fields, float64(bits.int(44, 18))/600, float64(bits.int(62, 17))/600)
		addAisNumber(fields, "SpeedOverGround", bits.uint(79, 6), 62, fromKnots)
		addAisNumber(fields, "CourseOverGround", bits.uint(85, 9), 359, radians)
	}
	fields["Context"] = prefix + "urn:mrn:imo:mmsi:" + mmsi
	return true
}

// decodeAisBinary decodes the inland ship data and weather reports, other
// binary messages do not have values for a vessel
func decodeAisBinary(bits aisBits, mmsi string, fields base.InputFields) bool {
	areaCode, functionalId := bits.uint(40, 10), bits.uint(50, 6)
	context := "vessels.urn:mrn:imo:mmsi:" + mmsi

	switch {
	case areaCode == 200 && functionalId == 10 && len(bits) >= 155:
		if length := bits.uint(104, 13); length != 0 {
			fields["Length"] = float64(length) / 10
		}
		if beam := bits.uint(117, 10); beam != 0 {
			fields["Beam"] = float64(beam) / 10
		}
		if draft := bits.uint(144, 11); draft != 0 {
			fields["Draft"] = float64(draft) / 100
		}
	case areaCode == 1 && functionalId == 31 && len(bits) >= 350:
		longitude, latitude := float64(bits.int(56, 25))/60000, float64(bits.int(81, 24))/60000
		if !addAisPosition(fields, longitude, latitude) {
			return false
		}
		addAisMeteo(bits, fields)
		// a station can report for multiple positions
		decimals := func(v float64) string {
			s := fmt.Sprintf("%.3f", v)
			return s[len(s)-3:]
		}
		context = "meteo.urn:mrn:imo:mmsi:" + mmsi + ":" + decimals(latitude) + decimals(longitude)
	default:
		return false
	}
	fields["DesignatedAreaCode"] = areaCode
	fields["FunctionalId"] = functionalId
	fields["Context"] = context
	return true
}

func addAisPosition(fields base.InputFields, longitude float64, latitude float64) bool {
	// 181 and 91 are not available, a transponder without a fix can send 0
	if math.Abs(longitude) > 180 || math.Abs(latitude) > 90 || longitude == 0 || latitude == 0 {
		return false
	}
	fields["Longitude"] = longitude
	fields["Latitude"] = latitude
	return true
}

func addAisNumber(fields base.InputFields, key string, value uint, max uint, convert func(float64) float64) {
	if value > max {
		fields[key] = nil
		return
	}
	fields[key] = convert(float64(value))
}

func addAisDimensions(fields base.InputFields, bow float64, stern float64, port float64, starboard float64) {
	if length := bow + stern; length != 0 {
		fields["Length"] = length
	}
	if bow != 0 {
		fields["FromBow"] = bow
	}
	if beam := port + starboard; beam != 0 {
		fields["Beam"] = beam
		if starboard != 0 {
			fields["FromCenter"] = beam/2 - starboard
		}
	}
}

// aisEta returns the first time after now, an ETA has no year
func aisEta(now time.Time, month int, day int, hour int, minute int) (time.Time, bool) {
	if month < 1 || month > 12 || day < 1 || day > 31 || hour > 23 || minute > 59 {
		return time.Time{}, false
	}
	eta := time.Date(now.Year(), time.Month(month), day, hour, minute, 0, 0, time.UTC)
	if eta.Before(now) {
		eta = time.Date(now.Year()+1, time.Month(month), day, hour, minute, 0, 0, time.UTC)
	}
	return eta, true
}
