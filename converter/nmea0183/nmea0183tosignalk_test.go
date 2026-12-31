package nmea0183_test

import (
	"encoding/json"
	"math"
	"reflect"
	"testing"

	"github.com/adrianmo/go-nmea"
	"github.com/wdantuma/signalk-server-go/converter/nmea0183"
	"github.com/wdantuma/signalk-server-go/signalk"
	nmea0183source "github.com/wdantuma/signalk-server-go/source/nmea0183"
	"github.com/wdantuma/signalk-server-go/store"
)

const self = "vessels.urn:mrn:imo:mmsi:244000138"

type testState struct{}

func (testState) GetName() string       { return "test" }
func (testState) GetVersion() string    { return "0" }
func (testState) GetSelf() string       { return self }
func (testState) GetDebug() bool        { return false }
func (testState) SetMMSI(string)        {}
func (testState) GetStore() store.Store { return nil }

func deg(v float64) float64 { return v * math.Pi / 180 }

// convert returns the deltas for sentences without a checksum
func convert(t *testing.T, sentences ...string) []signalk.DeltaJson {
	t.Helper()
	converter, err := nmea0183.NewNmea0183ToSignalk(testState{})
	if err != nil {
		t.Fatal(err)
	}
	input := make(chan nmea.Sentence, len(sentences))
	for _, raw := range sentences {
		sentence, err := nmea0183source.Parse(raw + "*" + nmea.Checksum(raw[1:]))
		if err != nil {
			t.Fatalf("%s: %v", raw, err)
		}
		input <- sentence
	}
	close(input)
	deltas := []signalk.DeltaJson{}
	for delta := range converter.Convert("test", input) {
		if _, err := json.Marshal(delta); err != nil {
			t.Fatalf("%v: %v", sentences, err)
		}
		deltas = append(deltas, delta)
	}
	return deltas
}

func values(delta signalk.DeltaJson) map[string]any {
	result := make(map[string]any)
	for _, value := range delta.Updates[0].Values {
		result[value.Path] = value.Value
	}
	return result
}

func equal(got any, want any) bool {
	if number, ok := want.(float64); ok {
		value, ok := got.(float64)
		return ok && math.Abs(value-number) <= 1e-4*math.Max(1, math.Abs(number))
	}
	if object, ok := want.(map[string]any); ok {
		value, ok := got.(map[string]any)
		if !ok || len(value) != len(object) {
			return false
		}
		for key := range object {
			if !equal(value[key], object[key]) {
				return false
			}
		}
		return true
	}
	return reflect.DeepEqual(got, want)
}

func check(t *testing.T, name string, got map[string]any, want map[string]any) {
	t.Helper()
	for path, value := range want {
		if actual, ok := got[path]; !ok || !equal(actual, value) {
			t.Errorf("%s: %q = %v, want %v", name, path, actual, value)
		}
	}
	for path, value := range got {
		if _, ok := want[path]; !ok {
			t.Errorf("%s: unexpected %q = %v", name, path, value)
		}
	}
}

func TestConvert(t *testing.T) {
	const rhumbline = "navigation.courseRhumbline."
	const greatCircle = "navigation.courseGreatCircle."
	waypoint := map[string]any{"latitude": 49.287333, "longitude": -123.1595}
	amsterdam := map[string]any{"latitude": 52.371997, "longitude": 4.909640}

	// want is nil when there should be no delta
	cases := []struct {
		sentence string
		want     map[string]any
	}{
		{"$GPAPB,A,A,0.10,R,N,A,V,011,M,DEST,012,T,013,M", map[string]any{
			rhumbline + "crossTrackError":                    -185.2,
			rhumbline + "bearingTrackMagnetic":               deg(11),
			rhumbline + "bearingOriginToDestinationMagnetic": deg(11),
			rhumbline + "bearingToDestinationTrue":           deg(12),
			rhumbline + "nextPoint.bearingTrue":              deg(12),
			rhumbline + "nextPoint.ID":                       "DEST",
			"steering.autopilot.target.headingMagnetic":      deg(13),
			"notifications.arrivalCircleEntered":             map[string]any{"method": []string{"sound", "visual"}, "state": "alarm", "message": "WP arrival circle entered!"},
			"notifications.perpendicularPassed":              nil,
		}},
		{"$GPAPB,V,A,0.10,R,N,V,V,011,M,DEST,011,M,011,M", nil},
		{"$GPBOD,045.,T,023.,M,DEST,START", map[string]any{
			rhumbline + "bearingTrackTrue":     deg(45),
			rhumbline + "bearingTrackMagnetic": deg(23),
			rhumbline + "nextPoint.ID":         "DEST",
			rhumbline + "previousPoint.ID":     "START",
		}},
		{"$GPBWC,225444,4917.24,N,12309.57,W,051.9,T,031.6,M,001.3,N,004", map[string]any{
			greatCircle + "nextPoint.position":   waypoint,
			greatCircle + "nextPoint.distance":   2407.6,
			greatCircle + "bearingTrackTrue":     deg(51.9),
			greatCircle + "bearingTrackMagnetic": deg(31.6),
		}},
		{"$GPBWC,225444,,,,,051.9,T,,M,,N,004", map[string]any{greatCircle + "bearingTrackTrue": deg(51.9)}},
		{"$GPBWR,225444,4917.24,N,12309.57,W,051.9,T,031.6,M,001.3,N,004", map[string]any{
			rhumbline + "nextPoint.position":   waypoint,
			rhumbline + "nextPoint.distance":   2407.6,
			rhumbline + "bearingTrackTrue":     deg(51.9),
			rhumbline + "bearingTrackMagnetic": deg(31.6),
		}},
		{"$IIDBK,035.53,f,010.83,M,005.85,F", map[string]any{"environment.depth.belowKeel": 10.83}},
		{"$IIDBS,035.53,f,010.83,M,005.85,F", map[string]any{"environment.depth.belowSurface": 10.83}},
		{"$IIDBT,035.53,f,010.83,M,005.85,F", map[string]any{"environment.depth.belowTransducer": 10.83}},
		{"$IIDBT,10,f,,M,,F", map[string]any{"environment.depth.belowTransducer": 3.048}},
		{"$IIDBT,,f,,M,10,F", map[string]any{"environment.depth.belowTransducer": 18.288}},
		{"$IIDBT,,f,,M,,F", nil},
		{"$IIDPT,4.1,0.0", map[string]any{"environment.depth.belowTransducer": 4.1}},
		{"$IIDPT,4.1,1.0", map[string]any{
			"environment.depth.belowTransducer":     4.1,
			"environment.depth.surfaceToTransducer": 1.0,
			"environment.depth.belowSurface":        5.1,
		}},
		{"$IIDPT,4.1,-1.0", map[string]any{
			"environment.depth.belowTransducer":  4.1,
			"environment.depth.transducerToKeel": 1.0,
			"environment.depth.belowKeel":        3.1,
		}},
		{"$GPGGA,172814.0,5222.3198,N,00454.5784,E,2,6,1.2,18.893,M,-25.669,M,2.0,0031", map[string]any{
			"navigation.position":                   amsterdam,
			"navigation.gnss.methodQuality":         "DGNSS fix",
			"navigation.gnss.satellites":            int64(6),
			"navigation.gnss.horizontalDilution":    1.2,
			"navigation.gnss.antennaAltitude":       18.893,
			"navigation.gnss.geoidalSeparation":     -25.669,
			"navigation.gnss.differentialAge":       2.0,
			"navigation.gnss.differentialReference": int64(31),
		}},
		{"$GPGGA,172814.0,,,,,0,,,,M,,M,,", map[string]any{
			"navigation.position":             nil,
			"navigation.gnss.antennaAltitude": nil,
			"navigation.gnss.methodQuality":   "no GPS",
		}},
		{"$GPGGA,172814.0,,,,,8,,,,M,,M,,", map[string]any{"navigation.gnss.methodQuality": "Simulator mode"}},
		{"$GPGGA,,,,,,,,,,,,,,", nil},
		{"$GPGLL,5222.3198,N,00454.5784,E,123519,A", map[string]any{"navigation.position": amsterdam}},
		{"$GPGLL,,,,,123519,V", map[string]any{"navigation.position": nil}},
		{"$GPGLL,,,,,,", nil},
		{"$GNGNS,111648.00,5222.3198,N,00454.5784,E,AN,12,0.8,8.5,-22.3,,,S", map[string]any{
			"navigation.position":                amsterdam,
			"navigation.gnss.methodQuality":      map[string]any{"GPS": "Autonomous", "GLONASS": "No Valid Fix"},
			"navigation.gnss.satellites":         int64(12),
			"navigation.gnss.horizontalDilution": 0.8,
			"navigation.gnss.antennaAltitude":    8.5,
			"navigation.gnss.geoidalSeparation":  -22.3,
			"navigation.gnss.status":             "Safe",
		}},
		{"$HCHDG,180.00,,,2.00,E", map[string]any{
			"navigation.headingMagnetic":   deg(180),
			"navigation.headingTrue":       deg(182),
			"navigation.magneticVariation": deg(2),
		}},
		{"$HCHDG,359.0,1.0,W,3.0,E", map[string]any{
			"navigation.headingCompass":    deg(359),
			"navigation.headingMagnetic":   deg(358),
			"navigation.headingTrue":       deg(1),
			"navigation.magneticDeviation": deg(-1),
			"navigation.magneticVariation": deg(3),
		}},
		{"$HCHDM,238.5,M", map[string]any{"navigation.headingMagnetic": deg(238.5)}},
		{"$GPHDT,0,T", map[string]any{"navigation.headingTrue": 0.0}},
		{"$GPHDT,,T", nil},
		{"$FTHSC,40.12,T,39.11,M", map[string]any{
			"steering.autopilot.target.headingTrue":     deg(40.12),
			"steering.autopilot.target.headingMagnetic": deg(39.11),
		}},
		{"$WIMDA,30.0,I,1.0159,B,20.0,C,10.0,C,50.0,,5.0,C,100.0,T,102.0,M,10.0,N,5.0,M", map[string]any{
			"environment.outside.pressure":            101590.0,
			"environment.outside.temperature":         293.15,
			"environment.water.temperature":           283.15,
			"environment.outside.humidity":            0.5,
			"environment.outside.dewPointTemperature": 278.15,
			"environment.wind.directionTrue":          deg(100),
			"environment.wind.directionMagnetic":      deg(102),
			"environment.wind.speedOverGround":        5.0,
		}},
		{"$RIMTA,25.0,C", map[string]any{"environment.outside.temperature": 298.15}},
		{"$RIMTW,15.2,C", map[string]any{"environment.water.temperature": 288.35}},
		{"$IIMWD,046.,T,045.,M,10.0,N,,M", map[string]any{
			"environment.wind.directionTrue":     deg(46),
			"environment.wind.directionMagnetic": deg(45),
			"environment.wind.speedTrue":         5.14444,
		}},
		{"$IIMWV,336,R,10.0,N,A", map[string]any{
			"environment.wind.angleApparent": deg(-24),
			"environment.wind.speedApparent": 5.14444,
		}},
		{"$IIMWV,24,T,36.0,K,A", map[string]any{
			"environment.wind.angleTrueWater": deg(24),
			"environment.wind.speedTrue":      10.0,
		}},
		{"$IIMWV,24,R,10.0,S,A", map[string]any{
			"environment.wind.angleApparent": deg(24),
			"environment.wind.speedApparent": 4.4704,
		}},
		{"$IIMWV,24,R,10.0,M,V", map[string]any{
			"environment.wind.angleApparent": nil,
			"environment.wind.speedApparent": nil,
		}},
		{"$ECRMB,A,0.100,L,001,002,4917.24,N,12309.57,W,001.3,052.5,-000.5,V", map[string]any{
			rhumbline + "nextPoint.position":         waypoint,
			rhumbline + "nextPoint.bearingTrue":      deg(52.5),
			rhumbline + "nextPoint.velocityMadeGood": 0.0,
			rhumbline + "nextPoint.distance":         2407.6,
			rhumbline + "nextPoint.ID":               "002",
			rhumbline + "previousPoint.ID":           "001",
			rhumbline + "crossTrackError":            185.2,
		}},
		{"$ECRMB,V,,,,,,,,,,,,", nil},
		{"$GPRMC,085412.500,A,5222.3198,N,00454.5784,E,10.0,251.34,030414,2.0,W", map[string]any{
			"navigation.position":                      amsterdam,
			"navigation.speedOverGround":               5.14444,
			"navigation.courseOverGroundTrue":          deg(251.34),
			"navigation.magneticVariation":             deg(-2),
			"navigation.magneticVariationAgeOfService": int64(1396515252),
			"navigation.datetime":                      "2014-04-03T08:54:12.500Z",
		}},
		{"$GPRMC,085412.000,V,,,,,,,030414,,", map[string]any{
			"navigation.position":             nil,
			"navigation.speedOverGround":      nil,
			"navigation.courseOverGroundTrue": nil,
			"navigation.magneticVariation":    nil,
			"navigation.datetime":             "2014-04-03T08:54:12.000Z",
		}},
		{"$GPROT,35.6,A", map[string]any{"navigation.rateOfTurn": deg(35.6) / 60}},
		{"$GPROT,35.6,V", nil},
		{"$IIRPM,E,1,2418.2,10.5,A", map[string]any{"propulsion.engine_1.revolutions": 40.30333}},
		{"$IIRPM,S,0,2418.2,10.5,V", map[string]any{"propulsion.shaft_0.revolutions": nil}},
		{"$IIRSA,10.5,A,,V", map[string]any{"steering.rudderAngle": deg(10.5)}},
		{"$BGRSA,18.0,A,,F", map[string]any{"steering.rudderAngle": deg(18)}},
		{"$IIRSA,10.5,V,,V", nil},
		{"$SKTHS,30.1,A", map[string]any{"navigation.headingTrue": deg(30.1)}},
		{"$SKTHS,30.1,V", nil},
		{"$IIVDR,10.0,T,12.0,M,1.0,N", map[string]any{"environment.current": map[string]any{
			"setTrue": deg(10), "setMagnetic": deg(12), "drift": 0.514444,
		}}},
		{"$IIVHW,,T,,M,0.00,N,0.00,K", map[string]any{"navigation.speedThroughWater": 0.0}},
		{"$IIVHW,201.1,T,200.0,M,,N,36.0,K", map[string]any{
			"navigation.headingTrue":       deg(201.1),
			"navigation.headingMagnetic":   deg(200),
			"navigation.speedThroughWater": 10.0,
		}},
		{"$IIVLW,10.0,N,2.0,N", map[string]any{"navigation.log": 18520.0, "navigation.trip.log": 3704.0}},
		{"$IIVPW,4.5,N,6.7,M", map[string]any{"performance.velocityMadeGood": 6.7}},
		{"$GPVTG,54.7,T,34.4,M,,N,36.0,K", map[string]any{
			"navigation.courseOverGroundTrue":     deg(54.7),
			"navigation.courseOverGroundMagnetic": deg(34.4),
			"navigation.speedOverGround":          10.0,
		}},
		{"$IIVWR,75,L,10.0,N,,M,,K", map[string]any{
			"environment.wind.angleApparent": deg(-75),
			"environment.wind.speedApparent": 5.14444,
		}},
		{"$IIVWT,30,R,,N,5.2,M,,K", map[string]any{
			"environment.wind.angleTrueWater": deg(30),
			"environment.wind.speedTrue":      5.2,
		}},
		{"$GPXTE,A,A,0.67,L,N", map[string]any{rhumbline + "crossTrackError": 1240.84}},
		{"$GPXTE,V,A,0.67,L,N", nil},
		{"$GPZDA,160012.71,11,03,2004,-1,00", map[string]any{"navigation.datetime": "2004-03-11T16:00:12.710Z"}},
		{"$GPZDA,160012.71,,,,,", nil},

		{"$PNKEP,01,10.0,N,18.5,K", map[string]any{"performance.targetSpeed": 5.14444}},
		{"$PNKEP,02,344.4", map[string]any{"performance.tackMagnetic": deg(344.4)}},
		{"$PNKEP,03,152.0,17.0,51.6", map[string]any{"performance.targetAngle": deg(152)}},

		{"$STALK,00,02,00,64,00", map[string]any{"environment.depth.belowTransducer": 3.048}},
		{"$STALK,10,01,02,58", map[string]any{"environment.wind.angleApparent": deg(-60)}},
		{"$STALK,99,00,FE", map[string]any{"navigation.magneticVariation": deg(2)}},
		{"$STALK,84,26", nil},
		{"$STALK,FF,00,00", nil},
		{"$PSMDST,R,84,26,00,00,40,00,E6,00,20", map[string]any{
			"navigation.headingMagnetic":                deg(180),
			"steering.autopilot.target.headingMagnetic": 0.0,
			"steering.rudderAngle":                      deg(-26),
			"steering.autopilot.state":                  "standby",
		}},
	}
	for _, c := range cases {
		deltas := convert(t, c.sentence)
		if c.want == nil {
			if len(deltas) != 0 {
				t.Errorf("%s: unexpected delta %v", c.sentence, values(deltas[0]))
			}
			continue
		}
		if len(deltas) != 1 {
			t.Errorf("%s: %d deltas", c.sentence, len(deltas))
			continue
		}
		if *deltas[0].Context != self {
			t.Errorf("%s: context %s", c.sentence, *deltas[0].Context)
		}
		check(t, c.sentence, values(deltas[0]), c.want)
	}
}

func TestAis(t *testing.T) {
	deltas := convert(t, "!AIVDM,1,1,,B,13aGra0P00PHid>NK9<2FOvHR624,0")
	if len(deltas) != 1 || *deltas[0].Context != "vessels.urn:mrn:imo:mmsi:244710052" {
		t.Fatalf("unexpected deltas %v", deltas)
	}
	got := values(deltas[0])
	if !equal(got[""], map[string]any{"mmsi": "244710052"}) || got["sensors.ais.class"] != "A" || got["navigation.state"] != "motoring" {
		t.Errorf("unexpected values %v", got)
	}
	// heading 511 is not available
	if heading, ok := got["navigation.headingTrue"]; !ok || heading != nil {
		t.Errorf("heading %v", heading)
	}

	// the own transponder does not clear the heading of the compass
	const own = "B3`dURP0006:N67UfpT03wgUwP06,0"
	if got = values(convert(t, "!AIVDM,1,1,,,"+own)[0]); !equal(got["navigation.position"], map[string]any{"latitude": 53.054935, "longitude": 5.385858}) {
		t.Errorf("position %v", got["navigation.position"])
	}
	got = values(convert(t, "!AIVDO,1,1,,,"+own)[0])
	if _, ok := got["navigation.headingTrue"]; ok || got["sensors.ais.class"] != "B" {
		t.Errorf("unexpected values %v", got)
	}
}

func TestAisFragments(t *testing.T) {
	first := "!AIVDM,2,1,0,A,53brRt4000010SG700iE@LE8@Tp4000000000153P615t0Ht0SCkjH4jC1C,0"
	second := "!AIVDM,2,2,0,A,`0000000001,2"
	other := "!AIVDM,2,1,1,A,53aISr01<UK10EET001HE9A8uELDp0000000001J50?3440Ht020DS2CQiCP,0"

	for name, sentences := range map[string][]string{
		"in order":       {first, second},
		"received twice": {first, first, second, second},
		"interleaved":    {first, other, second},
	} {
		deltas := convert(t, sentences...)
		if len(deltas) != 1 {
			t.Errorf("%s: %d deltas", name, len(deltas))
			continue
		}
		got := values(deltas[0])
		report := map[string]any{"mmsi": "246326000", "name": "UTGERDINA", "communication": map[string]any{"callsignVhf": "PH510"}}
		if !equal(got[""], report) || got["navigation.destination.commonName"] != "OOI SILEN" {
			t.Errorf("%s: unexpected values %v", name, got)
		}
	}
	for name, sentences := range map[string][]string{
		"no first":      {second},
		"only first":    {first},
		"other message": {other, second},
	} {
		if deltas := convert(t, sentences...); len(deltas) != 0 {
			t.Errorf("%s: %d deltas", name, len(deltas))
		}
	}
}

func TestSatellitesInView(t *testing.T) {
	first := "$GPGSV,2,1,05,17,21,042,47,25,28,240,47,12,73,220,52,23,05,241,"
	second := "$GPGSV,2,2,05,33,09,244,"

	for name, sentences := range map[string][]string{
		"in order":       {first, second},
		"received twice": {first, first, second, second},
	} {
		deltas := convert(t, sentences...)
		if len(deltas) != 1 {
			t.Errorf("%s: %d deltas", name, len(deltas))
			continue
		}
		view := values(deltas[0])["navigation.gnss.satellitesInView"].(map[string]any)
		satellites := view["satellites"].([]map[string]any)
		if view["count"] != int64(5) || view["gnss"] != "GPS" || len(satellites) != 5 {
			t.Errorf("%s: unexpected values %v", name, view)
			continue
		}
		if satellites[0]["SNR"] != int64(47) || satellites[3]["SNR"] != nil {
			t.Errorf("%s: unexpected satellites %v", name, satellites)
		}
	}
	if deltas := convert(t, second); len(deltas) != 0 {
		t.Errorf("incomplete: %d deltas", len(deltas))
	}
}

func TestDsc(t *testing.T) {
	// position report with the decimals in DSE
	deltas := convert(t,
		"$CDDSC,20,3380400790,00,21,26,1423108312,2019,,,B,E",
		"$CDDSE,1,1,A,3380400790,00,45894494")
	if len(deltas) != 2 {
		t.Fatalf("%d deltas", len(deltas))
	}
	for i, want := range []map[string]any{
		{"latitude": 42 + 31.0/60, "longitude": -(83 + 12.0/60)},
		{"latitude": 42 + 31.4589/60, "longitude": -(83 + 12.4494/60)},
	} {
		if *deltas[i].Context != "vessels.urn:mrn:imo:mmsi:338040079" {
			t.Errorf("context %s", *deltas[i].Context)
		}
		position := values(deltas[i])["navigation.position"].(map[string]any)
		for key, value := range want {
			if math.Abs(position[key].(float64)-value.(float64)) > 1e-7 {
				t.Errorf("%d: %s %v, want %v", i, key, position[key], value)
			}
		}
	}

	// distress alert, without category and the last fields
	deltas = convert(t, "$CDDSC,12,3380400790,,10,,1423108312,2019")
	if len(deltas) != 1 {
		t.Fatalf("%d deltas", len(deltas))
	}
	check(t, "distress", values(deltas[0]), map[string]any{
		"navigation.position": map[string]any{"latitude": 42.516667, "longitude": -83.2},
		"notifications.mob":   map[string]any{"message": "DSC Distress Received! Nature of distress: mob"},
	})
}

func TestSeatalkPosition(t *testing.T) {
	deltas := convert(t, "$STALK,50,02,35,B8,0B", "$STALK,51,02,05,A0,8F")
	if len(deltas) != 1 {
		t.Fatalf("%d deltas", len(deltas))
	}
	check(t, "position", values(deltas[0]), map[string]any{
		"navigation.position": map[string]any{"latitude": 53.5, "longitude": 5.666667},
	})
}
