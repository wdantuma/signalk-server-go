package filter

import (
	"testing"

	"github.com/wdantuma/signalk-server-go/ref"
	"github.com/wdantuma/signalk-server-go/signalk"
)

const (
	self  = "vessels.urn:mrn:imo:mmsi:244000138"
	other = "vessels.urn:mrn:imo:mmsi:244060807"
)

func subscribeTo(context string) signalk.SubscribeJson {
	return signalk.SubscribeJson{Context: context, Subscribe: []signalk.SubscribeJsonSubscribeElem{{Path: ref.String("*")}}}
}

// passes returns the contexts that get through the filter
func passes(f *Filter, contexts ...string) []string {
	input := make(chan signalk.DeltaJson)
	go func() {
		for _, context := range contexts {
			input <- signalk.DeltaJson{Context: ref.String(context)}
		}
		close(input)
	}()
	passed := []string{}
	for delta := range f.Filter(input) {
		passed = append(passed, *delta.Context)
	}
	return passed
}

func TestSubscribe(t *testing.T) {
	for _, test := range []struct {
		subscribe Subscribe
		context   string
		want      int
	}{
		{Self, "", 1},
		{All, "", 2},
		{None, "", 0},
		{None, "vessels.*", 2},
		{None, other, 1},
		{Self, other, 2},
	} {
		f := NewFilter(self)
		f.Subscribe = test.subscribe
		if test.context != "" {
			f.UpdateSubscription(subscribeTo(test.context))
		}
		if got := passes(f, self, other); len(got) != test.want {
			t.Errorf("%+v passes %v", test, got)
		}
	}
}

// A client can subscribe while deltas are sent to it, run with -race
func TestSubscribeWhileFiltering(t *testing.T) {
	const count = 200
	f := NewFilter(self)
	f.Subscribe = None
	f.UpdateSubscription(subscribeTo(self))

	done := make(chan struct{})
	go func() {
		defer close(done)
		for i := 0; i < count; i++ {
			f.UpdateSubscription(subscribeTo("atons.*"))
		}
	}()
	contexts := make([]string, count)
	for i := range contexts {
		contexts[i] = self
	}
	if got := passes(f, contexts...); len(got) != count {
		t.Errorf("%d of %d passed", len(got), count)
	}
	<-done
}

func TestSubscribeWithoutPath(t *testing.T) {
	f := NewFilter(self)
	f.UpdateSubscription(signalk.SubscribeJson{Context: self, Subscribe: []signalk.SubscribeJsonSubscribeElem{{}, {Path: ref.String("*")}}})
	if len(f.Subscriptions) != 1 || len(f.Subscriptions[0].Paths) != 1 {
		t.Errorf("got %+v", f.Subscriptions)
	}
}
