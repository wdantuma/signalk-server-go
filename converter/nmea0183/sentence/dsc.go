package sentence

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"sync"

	"github.com/adrianmo/go-nmea"
	"github.com/wdantuma/signalk-server-go/converter/base"
)

const (
	dscDistress      = "12"
	dscRoutine       = "00"
	dscSafety        = "08"
	dscIndividual    = "20"
	dscShipPosition  = "21"
	maxDscPositions  = 16
	vesselMmsiPrefix = "vessels.urn:mrn:imo:mmsi:"
)

var natureOfDistressMapping = map[string]string{
	"00": "fire",
	"01": "flooding",
	"02": "collision",
	"03": "grounding",
	"04": "listing",
	"05": "sinking",
	"06": "adrift",
	"07": "undesignated",
	"08": "abandon",
	"09": "piracy",
	"10": "mob",
	"12": "epirb",
}

// The address is a 9 digit MMSI, normally followed by a 0
var dscAddress = regexp.MustCompile(`^(\d{9})\d?$`)
var dscPosition = regexp.MustCompile(`^([0-3])(\d{2})(\d{2})(\d{3})(\d{2})$`)

type dscReport struct {
	key       string
	context   string
	latitude  float64
	longitude float64
}

// DscPositions has the last positions received with DSC, in whole minutes. A
// following DSE sentence has the decimals.
type DscPositions struct {
	mutex   sync.Mutex
	reports []dscReport
}

func NewDscPositions() *DscPositions {
	return &DscPositions{}
}

func (p *DscPositions) forget(key string) {
	p.mutex.Lock()
	defer p.mutex.Unlock()
	for i := range p.reports {
		if p.reports[i].key == key {
			p.reports = append(p.reports[:i], p.reports[i+1:]...)
			return
		}
	}
}

func (p *DscPositions) remember(report dscReport) {
	p.forget(report.key)
	p.mutex.Lock()
	defer p.mutex.Unlock()
	p.reports = append(p.reports, report)
	if len(p.reports) > maxDscPositions {
		p.reports = p.reports[1:]
	}
}

func (p *DscPositions) get(key string) (dscReport, bool) {
	p.mutex.Lock()
	defer p.mutex.Unlock()
	for _, report := range p.reports {
		if report.key == key {
			return report, true
		}
	}
	return dscReport{}, false
}

func parseDscAddress(address string) (string, bool) {
	match := dscAddress.FindStringSubmatch(address)
	if match == nil {
		return "", false
	}
	return match[1], true
}

func parseDscPosition(value string) (latitude float64, longitude float64, ok bool) {
	match := dscPosition.FindStringSubmatch(value)
	if match == nil {
		return 0, 0, false
	}
	number := func(i int) float64 {
		v, _ := strconv.ParseFloat(match[i], 64)
		return v
	}
	latitude = number(2) + number(3)/60
	longitude = number(4) + number(5)/60
	if latitude > 90 || longitude > 180 {
		return 0, 0, false // all nines when the position is unknown
	}
	quadrant := match[1] // NE, NW, SE, SW
	if quadrant == "1" || quadrant == "3" {
		longitude = -longitude
	}
	if quadrant == "2" || quadrant == "3" {
		latitude = -latitude
	}
	return latitude, longitude, true
}

func getContext(fields base.InputFields) *string {
	context, ok := fields["Context"].(string)
	if !ok {
		return nil
	}
	return &context
}

func NewDSC(positions *DscPositions) *SentenceBase {
	s := NewSentenceBase("DSC")

	s.Decode = func(sentence nmea.Sentence, source string, fields base.InputFields) bool {
		dsc, ok := sentence.(nmea.DSC)
		if !ok {
			return false
		}
		sender, ok := parseDscAddress(dsc.Address)
		if !ok || dsc.FormatSpecifier == "" {
			return false
		}
		mmsi := sender

		// the category of a distress alert is implied by the format
		category := dsc.Category
		if category == "" && dsc.FormatSpecifier == dscDistress {
			category = dscDistress
		}
		distress := category == dscDistress
		shipPosition := dsc.DistressCauseOrTeleCommand1 == dscShipPosition &&
			(category == dscRoutine || (category == dscSafety && dsc.FormatSpecifier == dscIndividual))

		if distress {
			nature := dsc.DistressCauseOrTeleCommand1
			// Other stations relay or acknowledge the distress of a vessel
			reported := dsc.FormatSpecifier != dscDistress
			if reported {
				nature = dsc.DistressCause
				if casualty, ok := parseDscAddress(dsc.MMSI); ok {
					mmsi = casualty
				}
			}
			name, ok := natureOfDistressMapping[nature]
			if !ok {
				name = "unassigned"
			}
			message := "DSC Distress Received! Nature of distress: " + name
			if reported {
				casualty := "vessel " + mmsi
				if mmsi == sender {
					casualty = "an unknown vessel"
				}
				if strings.HasSuffix(dsc.DistressCauseOrTeleCommand1, "10") {
					message = fmt.Sprintf("DSC distress acknowledgement received for %s (acknowledged by %s)", casualty, sender)
				} else {
					message = fmt.Sprintf("DSC distress relay received for %s (relayed by %s)", casualty, sender)
				}
				message += ". Nature of distress: " + name
				if dsc.Acknowledgement != "" {
					message += ". Acknowledgement: " + dsc.Acknowledgement
				}
			}
			fields["Notification"] = name
			fields["Message"] = message
		} else if !shipPosition {
			fields["Notification"] = "dsc_parser"
			fields["Message"] = "DSC Message Not Handled: " + dsc.Raw
		}

		fields["Context"] = vesselMmsiPrefix + mmsi
		key := source + "/" + sender
		positions.forget(key)
		if distress || shipPosition {
			if latitude, longitude, ok := parseDscPosition(dsc.PositionOrCanal); ok {
				fields["Latitude"] = latitude
				fields["Longitude"] = longitude
				positions.remember(dscReport{key: key, context: vesselMmsiPrefix + mmsi, latitude: latitude, longitude: longitude})
			}
		}
		return true
	}

	s.Fields = append(s.Fields,
		base.Field{
			Context: getContext,
		},
		base.Field{
			Node:   "navigation.position",
			Filter: contains("Latitude", "Longitude"),
			Value:  positionValue,
		},
		base.Field{
			NodeFunc: func(fields base.InputFields) string {
				return "notifications." + StringValue(fields["Notification"])
			},
			Filter: contains("Notification"),
			Value: func(fields base.InputFields) interface{} {
				return map[string]interface{}{"message": fields["Message"]}
			},
		},
	)

	return s
}
