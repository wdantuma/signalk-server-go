package nmea0183

import (
	"strings"

	"github.com/adrianmo/go-nmea"
)

// RawSentence is a sentence go-nmea has no parser for. Its fields are decoded
// by the sentence converter.
type RawSentence struct {
	nmea.BaseSentence
}

func newRawSentence(s nmea.BaseSentence) (nmea.Sentence, error) {
	return RawSentence{BaseSentence: s}, nil
}

// Index of the latitude, N/S, longitude and E/W fields
var positionFields = map[string]int{
	nmea.TypeBWC: 1,
	nmea.TypeBWR: 1,
	nmea.TypeGGA: 1,
	nmea.TypeGLL: 0,
	nmea.TypeGNS: 1,
	nmea.TypeRMB: 5,
	nmea.TypeRMC: 2,
}

// Empty number fields are parsed as NaN and MaxInt64, so that a converter can
// tell "not available" from 0.
var parser = nmea.SentenceParser{
	NaNForEmptyFloat:    true,
	MaxInt64ForEmptyInt: true,
	OnBaseSentence:      normalize,
	CustomParsers: map[string]nmea.ParserFunc{
		nmea.TypeGGA: newGGA,
		"ALK":        newRawSentence, // $STALK, Seatalk
		"SMDST":      newRawSentence, // $PSMDST, Seatalk
		"BVE":        newRawSentence, // $PBVE, CruzPro
		"NKEP":       newRawSentence, // $PNKEP, NKE
	},
}

// newGGA is the parser of go-nmea without the check on the fix quality, it does
// not know the manual (7) and simulator (8) modes.
func newGGA(s nmea.BaseSentence) (nmea.Sentence, error) {
	p := nmea.NewParser(s, nmea.WithNaNForEmptyFloat(true), nmea.WithMaxInt64ForEmptyInt(true))
	p.AssertType(nmea.TypeGGA)
	return nmea.GGA{
		BaseSentence:  s,
		Time:          p.Time(0, "time"),
		Latitude:      p.LatLong(1, 2, "latitude"),
		Longitude:     p.LatLong(3, 4, "longitude"),
		FixQuality:    p.String(5, "fix quality"),
		NumSatellites: p.Int64(6, "number of satellites"),
		HDOP:          p.Float64(7, "hdop"),
		Altitude:      p.Float64(8, "altitude"),
		Separation:    p.Float64(10, "separation"),
		DGPSAge:       p.String(12, "dgps age"),
		DGPSId:        p.String(13, "dgps id"),
	}, p.Err()
}

// normalize changes fields for which go-nmea would reject the whole sentence
func normalize(s *nmea.BaseSentence) error {
	for i := range s.Fields {
		s.Fields[i] = strings.TrimSpace(s.Fields[i])
	}
	switch s.Type {
	case nmea.TypeRSA:
		// Some instruments send another status for a port rudder they do not have
		if len(s.Fields) == 4 && s.Fields[2] == "" {
			s.Fields[3] = nmea.StatusInvalid
		}
	case nmea.TypeDSC:
		// The last fields can be missing in a distress alert
		for len(s.Fields) >= 4 && len(s.Fields) < 11 {
			s.Fields = append(s.Fields, "")
		}
	}

	start, ok := positionFields[s.Type]
	if !ok || len(s.Fields) < start+4 {
		return nil
	}
	// An empty latitude and longitude are parsed as NaN
	position := s.Fields[start : start+4]
	for _, field := range position {
		if field == "" {
			copy(position, []string{"NaN", nmea.North, "NaN", nmea.East})
			break
		}
	}
	return nil
}

// Parse parses a single NMEA 0183 sentence
func Parse(raw string) (nmea.Sentence, error) {
	return parser.Parse(raw)
}
