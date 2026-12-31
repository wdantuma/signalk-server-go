package sentence

import (
	"math"
	"regexp"
	"strconv"

	"github.com/adrianmo/go-nmea"
	"github.com/wdantuma/signalk-server-go/converter/base"
)

const dseEnhancedPosition = "00"

var dseMinuteFractions = regexp.MustCompile(`^(\d{4})(\d{4})$`)

// refine adds the ten thousandths of a minute to a position in whole minutes
func refine(degrees float64, fraction string) float64 {
	v, _ := strconv.ParseFloat(fraction, 64)
	return math.Copysign(math.Abs(degrees)+v/10000/60, degrees)
}

func NewDSE(positions *DscPositions) *SentenceBase {
	s := NewSentenceBase("DSE")

	s.Decode = func(sentence nmea.Sentence, source string, fields base.InputFields) bool {
		dse, ok := sentence.(nmea.DSE)
		if !ok || dse.TotalNumber != 1 || dse.Number != 1 {
			return false
		}
		mmsi, ok := parseDscAddress(dse.MMSI)
		if !ok {
			return false
		}
		report, ok := positions.get(source + "/" + mmsi)
		if !ok {
			return false
		}
		for _, dataSet := range dse.DataSets {
			match := dseMinuteFractions.FindStringSubmatch(dataSet.Data)
			if dataSet.Code == dseEnhancedPosition && match != nil {
				fields["Context"] = report.context
				fields["Latitude"] = refine(report.latitude, match[1])
				fields["Longitude"] = refine(report.longitude, match[2])
				return true
			}
		}
		return false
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
	)

	return s
}
