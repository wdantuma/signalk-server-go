// Package derived calculates values from the values of the sources
package derived

import (
	"math"
	"time"

	"github.com/wdantuma/signalk-server-go/ref"
	"github.com/wdantuma/signalk-server-go/signalk"
	"github.com/wdantuma/signalk-server-go/signalkserver/state"
)

const (
	speedApparent     = "environment.wind.speedApparent"
	angleApparent     = "environment.wind.angleApparent"
	speedTrue         = "environment.wind.speedTrue"
	angleTrueWater    = "environment.wind.angleTrueWater"
	windOverGround    = "environment.wind.speedOverGround"
	directionTrue     = "environment.wind.directionTrue"
	speedThroughWater = "navigation.speedThroughWater"
	speedOverGround   = "navigation.speedOverGround"
	courseOverGround  = "navigation.courseOverGroundTrue"
	headingTrue       = "navigation.headingTrue"
	headingMagnetic   = "navigation.headingMagnetic"
	magneticVariation = "navigation.magneticVariation"
)

const (
	// maxAge is how long a value can be used after it is received
	maxAge = 10 * time.Second
	// below this speed (m/s) a GPS has no usable course
	minCourseSpeed = 0.1
)

type measurement struct {
	value    float64
	valid    bool
	received time.Time
}

// windOutput is a pair of values that is calculated together
type windOutput struct {
	speedPath string
	anglePath string
	calculate func() (speed float64, angle float64, ok bool)
	published bool
}

type trueWind struct {
	state   state.ServerState
	now     func() time.Time
	values  map[string]measurement
	outputs []*windOutput
}

// NewTrueWind calculates the true wind of the own vessel, relative to the water
// and over the ground. Nothing is calculated when an instrument sends it.
func NewTrueWind(state state.ServerState) *trueWind {
	w := &trueWind{state: state, now: time.Now, values: make(map[string]measurement)}
	w.outputs = []*windOutput{
		{speedPath: speedTrue, anglePath: angleTrueWater, calculate: w.throughWater},
		{speedPath: windOverGround, anglePath: directionTrue, calculate: w.overGround},
	}
	for _, path := range []string{speedApparent, angleApparent, speedTrue, angleTrueWater, windOverGround, directionTrue,
		speedThroughWater, speedOverGround, courseOverGround, headingTrue, headingMagnetic, magneticVariation} {
		w.values[path] = measurement{}
	}
	return w
}

// Derive passes the input on, with the calculated values added as new deltas
func (w *trueWind) Derive(input <-chan signalk.DeltaJson) <-chan signalk.DeltaJson {
	output := make(chan signalk.DeltaJson)
	go func() {
		defer close(output)
		for delta := range input {
			windReceived := w.receive(delta)
			output <- delta
			if windReceived {
				if derived, ok := w.derive(); ok {
					output <- derived
				}
			}
		}
	}()
	return output
}

// receive returns true when the delta has an apparent wind value
func (w *trueWind) receive(delta signalk.DeltaJson) bool {
	if delta.Context == nil || *delta.Context != w.state.GetSelf() {
		return false
	}
	windReceived := false
	for _, update := range delta.Updates {
		for _, v := range update.Values {
			if _, ok := w.values[v.Path]; !ok {
				continue
			}
			value, valid := v.Value.(float64)
			w.values[v.Path] = measurement{value: value, valid: valid, received: w.now()}
			if v.Path == speedApparent || v.Path == angleApparent {
				windReceived = true
			}
		}
	}
	return windReceived
}

func (w *trueWind) isRecent(path string) bool {
	received := w.values[path].received
	return !received.IsZero() && w.now().Sub(received) <= maxAge
}

func (w *trueWind) get(path string) (float64, bool) {
	m := w.values[path]
	return m.value, m.valid && w.isRecent(path)
}

func (w *trueWind) derive() (signalk.DeltaJson, bool) {
	update := signalk.DeltaJsonUpdatesElem{}
	add := func(path string, value interface{}) {
		update.Values = append(update.Values, signalk.DeltaJsonUpdatesElemValuesElem{Path: path, Value: value})
	}
	for _, output := range w.outputs {
		if w.isRecent(output.speedPath) || w.isRecent(output.anglePath) {
			output.published = false // an instrument sends it
			continue
		}
		speed, angle, ok := output.calculate()
		if ok {
			add(output.speedPath, speed)
			add(output.anglePath, angle)
		} else if output.published {
			// do not leave an old value when an input is lost
			add(output.speedPath, nil)
			add(output.anglePath, nil)
		}
		output.published = ok
	}
	if len(update.Values) == 0 {
		return signalk.DeltaJson{}, false
	}
	update.Timestamp = ref.UTCTimeStamp(w.now())
	update.Source = &signalk.Source{Label: "derived", Type: "signalk"}
	return signalk.DeltaJson{Context: ref.String(w.state.GetSelf()), Updates: []signalk.DeltaJsonUpdatesElem{update}}, true
}

// throughWater returns the angle relative to the bow, negative to port
func (w *trueWind) throughWater() (float64, float64, bool) {
	speed, speedOk := w.get(speedApparent)
	angle, angleOk := w.get(angleApparent)
	boatSpeed, boatSpeedOk := w.get(speedThroughWater)
	if !speedOk || !angleOk || !boatSpeedOk {
		return 0, 0, false
	}
	ahead := speed*math.Cos(angle) - boatSpeed
	starboard := speed * math.Sin(angle)
	return math.Hypot(ahead, starboard), math.Atan2(starboard, ahead), true
}

// overGround returns the direction the wind comes from, relative to true north
func (w *trueWind) overGround() (float64, float64, bool) {
	speed, speedOk := w.get(speedApparent)
	angle, angleOk := w.get(angleApparent)
	boatSpeed, boatSpeedOk := w.get(speedOverGround)
	heading, headingOk := w.heading()
	if !speedOk || !angleOk || !boatSpeedOk || !headingOk {
		return 0, 0, false
	}
	course, courseOk := w.get(courseOverGround)
	if boatSpeed < minCourseSpeed {
		boatSpeed = 0
	} else if !courseOk {
		return 0, 0, false
	}
	north := speed*math.Cos(heading+angle) - boatSpeed*math.Cos(course)
	east := speed*math.Sin(heading+angle) - boatSpeed*math.Sin(course)
	direction := math.Atan2(east, north)
	if direction < 0 {
		direction += 2 * math.Pi
	}
	return math.Hypot(north, east), direction, true
}

func (w *trueWind) heading() (float64, bool) {
	if heading, ok := w.get(headingTrue); ok {
		return heading, true
	}
	heading, headingOk := w.get(headingMagnetic)
	variation, variationOk := w.get(magneticVariation)
	return heading + variation, headingOk && variationOk
}
