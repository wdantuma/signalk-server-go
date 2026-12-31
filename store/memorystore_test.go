package store

import (
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/wdantuma/signalk-server-go/signalk"
)

const vessel = "vessels.urn:mrn:imo:mmsi:244000138"

func delta(path string, value interface{}) signalk.DeltaJson {
	context := vessel
	timestamp := signalk.Timestamp(time.Now().UTC().Format(signalk.TIME_FORMAT))
	return signalk.DeltaJson{Context: &context, Updates: []signalk.DeltaJsonUpdatesElem{{
		Source:    &signalk.Source{Label: "test"},
		Timestamp: &timestamp,
		Values:    []signalk.DeltaJsonUpdatesElemValuesElem{{Path: path, Value: value}},
	}}}
}

// Reads as the REST API does while the deltas are stored, run with -race
func TestReadWhileStoring(t *testing.T) {
	const count = 500
	s := NewMemoryStore()
	input := make(chan signalk.DeltaJson)
	output := s.Store(input)

	done := make(chan struct{})
	var readers sync.WaitGroup
	for i := 0; i < 4; i++ {
		readers.Add(1)
		go func() {
			defer readers.Done()
			for {
				select {
				case <-done:
					return
				default:
				}
				for _, v := range s.GetList(vessel) {
					if v == nil || v.Source.Label != "test" {
						t.Errorf("got %+v", v)
						return
					}
				}
				s.Get(vessel + "/path.0100")
			}
		}()
	}

	// in reverse, so that every new path moves the index
	for i := count - 1; i >= 0; i-- {
		input <- delta(fmt.Sprintf("path.%04d", i), i)
		<-output
	}
	close(done)
	readers.Wait()

	values := s.GetList(vessel)
	if len(values) != count {
		t.Fatalf("got %d values", len(values))
	}
	for i, v := range values {
		if v.Value != i {
			t.Fatalf("value %d is %v", i, v.Value)
		}
	}
}
