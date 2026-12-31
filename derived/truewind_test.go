package derived

import (
	"math"
	"testing"
	"time"

	"github.com/wdantuma/signalk-server-go/ref"
	"github.com/wdantuma/signalk-server-go/signalk"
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

type fields map[string]any

func deg(v float64) float64 { return v * math.Pi / 180 }

type tester struct {
	*testing.T
	wind *trueWind
	time time.Time
}

func newTester(t *testing.T) *tester {
	test := &tester{T: t, wind: NewTrueWind(testState{}), time: time.Now()}
	test.wind.now = func() time.Time { return test.time }
	return test
}

// send returns the calculated values, nil when there are none
func (t *tester) send(context string, values fields) fields {
	t.Helper()
	update := signalk.DeltaJsonUpdatesElem{}
	for path, value := range values {
		update.Values = append(update.Values, signalk.DeltaJsonUpdatesElemValuesElem{Path: path, Value: value})
	}
	input := make(chan signalk.DeltaJson, 1)
	input <- signalk.DeltaJson{Context: ref.String(context), Updates: []signalk.DeltaJsonUpdatesElem{update}}
	close(input)
	var deltas []signalk.DeltaJson
	for delta := range t.wind.Derive(input) {
		deltas = append(deltas, delta)
	}
	if len(deltas) == 0 || len(deltas[0].Updates[0].Values) != len(values) {
		t.Fatalf("input is not passed on: %v", deltas)
	}
	if len(deltas) == 1 {
		return nil
	}
	result := fields{}
	for _, value := range deltas[1].Updates[0].Values {
		result[value.Path] = value.Value
	}
	return result
}

func (t *tester) check(got fields, want fields) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for path, value := range want {
		actual, ok := got[path]
		if !ok {
			t.Errorf("%s is missing", path)
			continue
		}
		number, isNumber := value.(float64)
		if !isNumber {
			if actual != value {
				t.Errorf("%s = %v, want %v", path, actual, value)
			}
			continue
		}
		if a, ok := actual.(float64); !ok || math.Abs(a-number) > 1e-9 {
			t.Errorf("%s = %v, want %v", path, actual, value)
		}
	}
}

func TestThroughWater(t *testing.T) {
	cases := []struct {
		name                          string
		apparent, angle, boat         float64
		expectedSpeed, expectedDegree float64
	}{
		{"not moving", 5, -30, 0, 5, -30},
		{"head wind", 8, 0, 3, 5, 0},
		{"running", 2, 180, 3, 5, 180},
		{"apparent wind on the beam", 4, 90, 3, 5, 180 - 53.13010235415598},
		{"port", 5, -53.13010235415598, 3, 4, -90},
	}
	for _, c := range cases {
		test := newTester(t)
		test.send(self, fields{speedThroughWater: c.boat})
		got := test.send(self, fields{speedApparent: c.apparent, angleApparent: deg(c.angle)})
		t.Log(c.name)
		test.check(got, fields{speedTrue: c.expectedSpeed, angleTrueWater: deg(c.expectedDegree)})
	}
}

func TestOverGround(t *testing.T) {
	wind := fields{speedApparent: 5.0, angleApparent: deg(-53.13010235415598)}
	want := fields{windOverGround: 4.0, directionTrue: deg(350)} // on port beam

	test := newTester(t)
	test.send(self, fields{speedOverGround: 3.0, courseOverGround: deg(80), headingTrue: deg(80)})
	test.check(test.send(self, wind), want)

	test = newTester(t)
	test.send(self, fields{speedOverGround: 3.0, courseOverGround: deg(80), headingMagnetic: deg(78), magneticVariation: deg(2)})
	test.check(test.send(self, wind), want)

	// sideways with the current: heading north, moving east
	test = newTester(t)
	test.send(self, fields{speedOverGround: 3.0, courseOverGround: deg(90), headingTrue: 0.0})
	test.check(test.send(self, fields{speedApparent: 5.0, angleApparent: deg(90)}), fields{windOverGround: 2.0, directionTrue: deg(90)})

	// no course when moored
	test = newTester(t)
	test.send(self, fields{speedOverGround: 0.002, headingTrue: deg(180)})
	test.check(test.send(self, fields{speedApparent: 5.0, angleApparent: deg(30)}), fields{windOverGround: 5.0, directionTrue: deg(210)})

	// but needed when moving
	test = newTester(t)
	test.send(self, fields{speedOverGround: 3.0, headingTrue: deg(180)})
	test.check(test.send(self, wind), nil)
}

func TestInputs(t *testing.T) {
	wind := fields{speedApparent: 5.0, angleApparent: 0.0}
	want := fields{speedTrue: 3.0, angleTrueWater: 0.0}
	cleared := fields{speedTrue: nil, angleTrueWater: nil}

	// no boat speed, or only that of another vessel
	test := newTester(t)
	test.check(test.send(self, wind), nil)
	test.send("vessels.urn:mrn:imo:mmsi:244000001", fields{speedThroughWater: 2.0})
	test.check(test.send(self, wind), nil)

	// a lost boat speed clears the values once
	test.send(self, fields{speedThroughWater: 2.0})
	test.check(test.send(self, wind), want)
	test.time = test.time.Add(maxAge + time.Second)
	test.check(test.send(self, wind), cleared)
	test.check(test.send(self, wind), nil)

	// and an invalid wind
	test.send(self, fields{speedThroughWater: 2.0})
	test.check(test.send(self, wind), want)
	test.check(test.send(self, fields{speedApparent: nil, angleApparent: nil}), cleared)

	// an instrument has precedence, until it stops
	test.send(self, fields{speedTrue: 9.0})
	test.check(test.send(self, wind), nil)
	test.time = test.time.Add(maxAge + time.Second)
	test.send(self, fields{speedThroughWater: 2.0})
	test.check(test.send(self, wind), want)
}
