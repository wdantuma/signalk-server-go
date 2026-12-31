package sentence

import (
	"sync"

	"github.com/adrianmo/go-nmea"
	"github.com/wdantuma/signalk-server-go/converter/base"
)

var gnssTalkerMapping = map[string]string{
	"GP": "GPS",
	"GL": "GLONASS",
	"GA": "GALILEO",
	"GB": "BEIDOU",
	"GQ": "QZSS",
}

const maxGsvMessages = 9

type gsvGroup struct {
	next       int64
	total      int64
	count      int64
	satellites []map[string]interface{}
}

// add returns true when all sentences of the group are received
func (g *gsvGroup) add(gsv nmea.GSV) bool {
	for _, info := range gsv.Info {
		if !isAvailable(info.SVPRNNumber) {
			continue
		}
		id := info.SVPRNNumber
		if (gsv.Talker == "GL" || gsv.Talker == "GN") && id >= 65 && id <= 96 {
			id -= 64 // GLONASS slot number
		}
		satellite := map[string]interface{}{"id": id, "elevation": nil, "azimuth": nil, "SNR": nil}
		if isAvailable(info.Elevation) {
			satellite["elevation"] = radians(float64(info.Elevation))
		}
		if isAvailable(info.Azimuth) {
			satellite["azimuth"] = radians(float64(info.Azimuth))
		}
		if isAvailable(info.SNR) {
			satellite["SNR"] = info.SNR
		}
		g.satellites = append(g.satellites, satellite)
	}
	g.next++
	return g.next > g.total
}

func NewGSV() *SentenceBase {
	s := NewSentenceBase("GSV")

	var mutex sync.Mutex
	groups := make(map[string]*gsvGroup)

	s.Decode = func(sentence nmea.Sentence, source string, fields base.InputFields) bool {
		gsv, ok := sentence.(nmea.GSV)
		if !ok {
			return false
		}
		mutex.Lock()
		defer mutex.Unlock()

		key := source + "/" + gsv.Talker
		if gsv.MessageNumber == 1 && gsv.TotalMessages >= 1 && gsv.TotalMessages <= maxGsvMessages {
			groups[key] = &gsvGroup{next: 1, total: gsv.TotalMessages, count: gsv.NumberSVsInView}
		}
		group, ok := groups[key]
		if ok && gsv.MessageNumber == group.next-1 {
			return false // sentence is received twice
		}
		if !ok || group.next != gsv.MessageNumber {
			delete(groups, key)
			return false
		}
		if !group.add(gsv) {
			return false
		}
		delete(groups, key)
		if int64(len(group.satellites)) > group.count {
			group.satellites = group.satellites[:max(group.count, 0)]
		}
		satellitesInView := map[string]interface{}{
			"count":      group.count,
			"satellites": group.satellites,
		}
		if gnss, ok := gnssTalkerMapping[gsv.Talker]; ok {
			satellitesInView["gnss"] = gnss
		}
		fields["SatellitesInView"] = satellitesInView
		return true
	}

	s.Fields = append(s.Fields,
		base.Field{
			Node:   "navigation.gnss.satellitesInView",
			Source: "SatellitesInView",
		},
	)

	return s
}
