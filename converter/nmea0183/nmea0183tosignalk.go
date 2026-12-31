package nmea0183

import (
	"github.com/adrianmo/go-nmea"
	"github.com/wdantuma/signalk-server-go/converter/nmea0183/sentence"
	"github.com/wdantuma/signalk-server-go/signalk"
	"github.com/wdantuma/signalk-server-go/signalkserver/state"
)

type nmea0183ToSignalk struct {
	sentence map[string]*sentence.SentenceBase
	state    state.ServerState
}

type Nmea0183ToSignalk interface {
	Convert(string, <-chan nmea.Sentence) <-chan signalk.DeltaJson
}

func NewNmea0183ToSignalk(state state.ServerState) (*nmea0183ToSignalk, error) {
	c := nmea0183ToSignalk{state: state, sentence: make(map[string]*sentence.SentenceBase)}
	c.addSentence(sentence.NewAPB())
	c.addSentence(sentence.NewBOD())
	c.addSentence(sentence.NewBWC())
	c.addSentence(sentence.NewBWR())
	c.addSentence(sentence.NewDBK())
	c.addSentence(sentence.NewDBS())
	c.addSentence(sentence.NewDBT())
	c.addSentence(sentence.NewDPT())
	c.addSentence(sentence.NewGGA())
	c.addSentence(sentence.NewGLL())
	c.addSentence(sentence.NewGNS())
	c.addSentence(sentence.NewGSV())
	c.addSentence(sentence.NewHDG())
	c.addSentence(sentence.NewHDM())
	c.addSentence(sentence.NewHDT())
	c.addSentence(sentence.NewHSC())
	c.addSentence(sentence.NewMDA())
	c.addSentence(sentence.NewMTA())
	c.addSentence(sentence.NewMTW())
	c.addSentence(sentence.NewMWD())
	c.addSentence(sentence.NewMWV())
	c.addSentence(sentence.NewRMB())
	c.addSentence(sentence.NewRMC())
	c.addSentence(sentence.NewROT())
	c.addSentence(sentence.NewRPM())
	c.addSentence(sentence.NewRSA())
	c.addSentence(sentence.NewTHS())
	c.addSentence(sentence.NewVDM())
	c.addSentence(sentence.NewVDO())
	c.addSentence(sentence.NewVDR())
	c.addSentence(sentence.NewVHW())
	c.addSentence(sentence.NewVLW())
	c.addSentence(sentence.NewVPW())
	c.addSentence(sentence.NewVTG())
	c.addSentence(sentence.NewVWR())
	c.addSentence(sentence.NewVWT())
	c.addSentence(sentence.NewXTE())
	c.addSentence(sentence.NewZDA())
	dscPositions := sentence.NewDscPositions()
	c.addSentence(sentence.NewDSC(dscPositions))
	c.addSentence(sentence.NewDSE(dscPositions))
	c.addSentence(sentence.NewALK())
	c.addSentence(sentence.NewPSMDST())
	c.addSentence(sentence.NewPBVE())
	c.addSentence(sentence.NewPNKEP())
	return &c, nil
}

func (c *nmea0183ToSignalk) addSentence(b *sentence.SentenceBase) {
	b.Init(c.state)
	c.sentence[b.Sentence] = b
}

func (c *nmea0183ToSignalk) getSentenceConverter(sentence nmea.Sentence) (*sentence.SentenceBase, bool) {
	pgnConverter, ok := c.sentence[sentence.DataType()]
	if ok {
		return pgnConverter, true
	}
	return nil, false
}

func (c *nmea0183ToSignalk) Convert(label string, sentenceSource <-chan nmea.Sentence) <-chan signalk.DeltaJson {
	output := make(chan signalk.DeltaJson)
	go func() {
		for {
			sentence, ok := <-sentenceSource
			if ok {
				sentenceConverter, ok := c.getSentenceConverter(sentence)
				if ok {
					delta, convertOk := sentenceConverter.Convert(sentence, label)
					if convertOk && delta.Context != nil {
						output <- delta
					}
				} else {
					if c.state.GetDebug() {
						// log.Printf("Sentence:%s:%s\n", sentence.TalkerID(), sentence.DataType())
					}
				}
			} else {
				break
			}
		}

		close(output)
	}()

	return output
}
