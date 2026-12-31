package sentence

import (
	"fmt"
	"sync"

	"github.com/adrianmo/go-nmea"
	"github.com/wdantuma/signalk-server-go/converter/base"
)

const (
	maxAisFragments = 9
	maxAisMessages  = 32
)

type aisMessage struct {
	key     string
	next    int64
	total   int64
	payload []byte
}

// aisAssembler joins the fragments of messages that need multiple sentences
type aisAssembler struct {
	mutex    sync.Mutex
	messages []aisMessage
}

func (a *aisAssembler) remove(key string) (aisMessage, bool) {
	for i, message := range a.messages {
		if message.key == key {
			a.messages = append(a.messages[:i], a.messages[i+1:]...)
			return message, true
		}
	}
	return aisMessage{}, false
}

// add returns the payload when the message is complete
func (a *aisAssembler) add(source string, vdm nmea.VDMVDO) ([]byte, bool) {
	if vdm.NumFragments == 1 {
		return vdm.Payload, true
	}
	if vdm.NumFragments < 1 || vdm.NumFragments > maxAisFragments {
		return nil, false
	}
	a.mutex.Lock()
	defer a.mutex.Unlock()
	key := fmt.Sprintf("%s/%s/%d", source, vdm.Prefix(), vdm.MessageID)
	message, ok := a.remove(key)
	if vdm.FragmentNumber == 1 {
		message, ok = aisMessage{key: key, next: 1, total: vdm.NumFragments}, true
	}
	if !ok || message.total != vdm.NumFragments {
		return nil, false
	}
	if vdm.FragmentNumber != message.next-1 { // otherwise the fragment is received twice
		if vdm.FragmentNumber != message.next {
			return nil, false
		}
		message.payload = append(message.payload, vdm.Payload...)
		message.next++
		if message.next > message.total {
			return message.payload, true
		}
	}
	a.messages = append(a.messages, message)
	if len(a.messages) > maxAisMessages {
		a.messages = a.messages[1:]
	}
	return nil, false
}

func newAis(name string) *SentenceBase {
	s := NewSentenceBase(name)

	assembler := &aisAssembler{}

	s.Decode = func(sentence nmea.Sentence, source string, fields base.InputFields) bool {
		vdm, ok := sentence.(nmea.VDMVDO)
		if !ok {
			return false
		}
		payload, ok := assembler.add(source, vdm)
		if !ok || !decodeAis(payload, fields) {
			return false
		}
		if name == nmea.TypeVDO {
			// Values the transponder of the own vessel does not have should not
			// clear the values of other instruments
			for key, value := range fields {
				if value == nil {
					delete(fields, key)
				}
			}
		}
		return true
	}

	s.Fields = append(s.Fields,
		base.Field{
			Context: getContext,
		},
		base.Field{
			Node: "",
			Value: func(fields base.InputFields) interface{} {
				report := map[string]interface{}{"mmsi": fields["Mmsi"]}
				if fields.Contains("Name") {
					report["name"] = fields["Name"]
				}
				if fields.Contains("CallSign") {
					report["communication"] = map[string]interface{}{"callsignVhf": fields["CallSign"]}
				}
				if fields.Contains("Imo") {
					report["registrations"] = map[string]interface{}{"imo": fmt.Sprintf("IMO %d", fields["Imo"])}
				}
				return report
			},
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
			Node:   "navigation.courseOverGroundTrue",
			Source: "CourseOverGround",
		},
		base.Field{
			Node:   "navigation.headingTrue",
			Source: "Heading",
		},
		base.Field{
			Node:   "navigation.rateOfTurn",
			Source: "RateOfTurn",
		},
		base.Field{
			Node:   "navigation.state",
			Source: "NavigationState",
		},
		base.Field{
			Node:   "navigation.specialManeuver",
			Source: "SpecialManeuver",
		},
		base.Field{
			Node:   "navigation.destination.commonName",
			Source: "Destination",
		},
		base.Field{
			Node:   "navigation.destination.eta",
			Source: "Eta",
		},
		base.Field{
			Node:   "design.length",
			Filter: contains("Length"),
			Value: func(fields base.InputFields) interface{} {
				return map[string]interface{}{"overall": fields["Length"]}
			},
		},
		base.Field{
			Node:   "design.beam",
			Source: "Beam",
		},
		base.Field{
			Node:   "design.draft",
			Filter: contains("Draft"),
			Value: func(fields base.InputFields) interface{} {
				return map[string]interface{}{"current": fields["Draft"]}
			},
		},
		base.Field{
			Node:   "design.aisShipType",
			Source: "ShipType",
		},
		base.Field{
			Node:   "sensors.ais.fromBow",
			Source: "FromBow",
		},
		base.Field{
			Node:   "sensors.ais.fromCenter",
			Source: "FromCenter",
		},
		base.Field{
			Node:   "sensors.ais.class",
			Source: "Class",
		},
		base.Field{
			Node:   "sensors.ais.designatedAreaCode",
			Source: "DesignatedAreaCode",
		},
		base.Field{
			Node:   "sensors.ais.functionalId",
			Source: "FunctionalId",
		},
		base.Field{
			Node:   "atonType",
			Source: "AtonType",
		},
		base.Field{
			Node:   "offPosition",
			Source: "OffPosition",
		},
		base.Field{
			Node:   "virtual",
			Source: "Virtual",
		},
	)
	for _, path := range aisMeteoPaths {
		s.Fields = append(s.Fields,
			base.Field{
				Node:   path,
				Source: path,
			},
		)
	}

	return s
}

// AIS reports of other vessels
func NewVDM() *SentenceBase {
	return newAis(nmea.TypeVDM)
}

// AIS reports of the own vessel
func NewVDO() *SentenceBase {
	return newAis(nmea.TypeVDO)
}
