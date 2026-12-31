package mayara

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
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

const (
	hello = `{"name":"mayara","version":"3.20.0","self":"vessels.self","timestamp":"2026-12-31T17:46:28.751Z","roles":["master"]}`
	gain  = `{"context":"vessels.self","updates":[{"$source":"mayara","meta":[{"path":"radars.r.controls.gain","value":{"id":4,"name":"Gain","dataType":"number"}}],"values":[{"path":"radars.r.controls.gain","value":{"value":49,"auto":true}}]}]}`
)

func newSource(t *testing.T, target string) *mayaraSource {
	t.Helper()
	u, err := url.Parse(target)
	if err != nil {
		t.Fatal(err)
	}
	s := newMayaraSource(u, testState{})
	s.reconnectWait = 10 * time.Millisecond
	return s
}

func next(t *testing.T, s *mayaraSource) signalk.DeltaJson {
	t.Helper()
	select {
	case delta := <-s.Source():
		return delta
	case <-time.After(5 * time.Second):
		t.Fatal("no delta received")
		return signalk.DeltaJson{}
	}
}

func TestStreamUrl(t *testing.T) {
	for target, want := range map[string]string{
		"http://127.0.0.1:6502":    "ws://127.0.0.1:6502/signalk/v1/stream?subscribe=none",
		"https://radar.local/sub/": "wss://radar.local/sub/signalk/v1/stream?subscribe=none",
	} {
		if got := newSource(t, target).streamUrl; got != want {
			t.Errorf("%s gave %s", target, got)
		}
	}
}

func TestConvert(t *testing.T) {
	s := newSource(t, "http://127.0.0.1:6502")

	delta, ok := s.convert([]byte(gain))
	if !ok || *delta.Context != self || len(delta.Updates) != 1 {
		t.Fatalf("got %v %+v", ok, delta)
	}
	update := delta.Updates[0]
	if update.Source == nil || update.Source.Label != label || update.Timestamp == nil {
		t.Errorf("source and timestamp are needed by the store, got %+v", update)
	}
	value, _ := update.Values[0].Value.(map[string]interface{})
	if update.Values[0].Path != "radars.r.controls.gain" || value["value"] != 49.0 || value["auto"] != true {
		t.Errorf("got %+v", update.Values)
	}

	// a target that is gone, and navigation data which should not be sent back
	delta, ok = s.convert([]byte(`{"updates":[{"timestamp":"2025-01-15T10:32:00Z","values":[{"path":"radars.r.targets.1","value":null},{"path":"navigation.speedOverGround","value":1}]}]}`))
	if !ok || len(delta.Updates[0].Values) != 1 || delta.Updates[0].Values[0].Value != nil || *delta.Updates[0].Timestamp != "2025-01-15T10:32:00Z" {
		t.Errorf("got %v %+v", ok, delta)
	}

	for _, message := range []string{
		hello,
		`{"updates":[{"values":[{"path":"navigation.speedOverGround","value":1}]}]}`,
		`{"updates":[{"meta":[{"path":"radars.r.controls.gain","value":{}}]}]}`,
		`not json`,
	} {
		if delta, ok := s.convert([]byte(message)); ok {
			t.Errorf("%s gave %+v", message, delta)
		}
	}
}

func TestReconnect(t *testing.T) {
	subscribed := make(chan string, 10)
	upgrader := websocket.Upgrader{}
	// closes the connection after every delta
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer conn.Close()
		_, message, _ := conn.ReadMessage()
		select {
		case subscribed <- string(message):
		default:
		}
		conn.WriteMessage(websocket.TextMessage, []byte(hello))
		conn.WriteMessage(websocket.TextMessage, []byte(gain))
	}))
	defer server.Close()

	s := newSource(t, server.URL)
	s.Start()
	defer s.Stop()
	for i := 0; i < 3; i++ {
		if delta := next(t, s); delta.Updates[0].Values[0].Path != "radars.r.controls.gain" {
			t.Errorf("got %+v", delta)
		}
		if message := <-subscribed; !strings.Contains(message, "radars.*") {
			t.Errorf("subscribed with %s", message)
		}
	}
}
