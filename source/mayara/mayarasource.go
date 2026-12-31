// Package mayara receives the radar controls, targets and notifications from a mayara-server
package mayara

import (
	"encoding/json"
	"log"
	"net/url"
	"strings"
	"time"

	"github.com/gorilla/websocket"
	"github.com/wdantuma/signalk-server-go/ref"
	"github.com/wdantuma/signalk-server-go/signalk"
	"github.com/wdantuma/signalk-server-go/signalkserver/state"
	"github.com/wdantuma/signalk-server-go/source/base"
)

const (
	label = "mayara"

	// only what mayara adds, it received the navigation data from this server
	subscribeMessage = `{"context":"vessels.self","subscribe":[{"path":"radars.*","policy":"instant"},{"path":"notifications.*","policy":"instant"}]}`

	writeWait = 10 * time.Second
	// the connection is lost when nothing, not even a pong, is received for this long
	readWait   = 60 * time.Second
	pingPeriod = 20 * time.Second
)

var pathPrefixes = []string{"radars.", "notifications."}

// streamDelta is the part of a delta that is used. The meta is left out, it has
// radar specific fields and is served by the capabilities of the radar API.
// The values can be null, for a target that is gone, signalk.DeltaJson refuses that.
type streamDelta struct {
	Updates []struct {
		Timestamp *signalk.Timestamp `json:"timestamp"`
		Values    []struct {
			Path  string      `json:"path"`
			Value interface{} `json:"value"`
		} `json:"values"`
	} `json:"updates"`
}

type mayaraSource struct {
	state         state.ServerState
	streamUrl     string
	source        chan signalk.DeltaJson
	done          chan struct{}
	reconnectWait time.Duration
}

// NewMayaraSource receives from the stream of the mayara-server at target, e.g. http://127.0.0.1:6502
func NewMayaraSource(target *url.URL, state state.ServerState) (base.DeltaSource, error) {
	return newMayaraSource(target, state), nil
}

func newMayaraSource(target *url.URL, state state.ServerState) *mayaraSource {
	u := target.JoinPath("/signalk/v1/stream")
	u.Scheme = strings.Replace(u.Scheme, "http", "ws", 1)
	u.RawQuery = "subscribe=none"
	return &mayaraSource{
		state:         state,
		streamUrl:     u.String(),
		source:        make(chan signalk.DeltaJson),
		done:          make(chan struct{}),
		reconnectWait: 5 * time.Second,
	}
}

func (s *mayaraSource) Source() <-chan signalk.DeltaJson {
	return s.source
}

func (s *mayaraSource) Label() string {
	return label
}

// Start keeps a connection to mayara, which can be started later than this server
func (s *mayaraSource) Start() error {
	go func() {
		lastError := ""
		for {
			connected, err := s.receive()
			if connected {
				lastError = ""
			}
			select {
			case <-s.done:
				return
			default:
			}
			// do not repeat the same error on every attempt
			if err.Error() != lastError {
				log.Printf("radar stream: %v, reconnecting", err)
				lastError = err.Error()
			}
			select {
			case <-s.done:
				return
			case <-time.After(s.reconnectWait):
			}
		}
	}()
	return nil
}

func (s *mayaraSource) Stop() {
	close(s.done)
}

// receive passes on the deltas until the connection is lost
func (s *mayaraSource) receive() (connected bool, err error) {
	conn, _, err := websocket.DefaultDialer.Dial(s.streamUrl, nil)
	if err != nil {
		return false, err
	}
	defer conn.Close()

	conn.SetWriteDeadline(time.Now().Add(writeWait))
	if err := conn.WriteMessage(websocket.TextMessage, []byte(subscribeMessage)); err != nil {
		return false, err
	}
	log.Printf("radar stream: connected to %s", s.streamUrl)

	conn.SetReadDeadline(time.Now().Add(readWait))
	conn.SetPongHandler(func(string) error { return conn.SetReadDeadline(time.Now().Add(readWait)) })
	closed := make(chan struct{})
	defer close(closed)
	go s.keepAlive(conn, closed)

	for {
		_, message, err := conn.ReadMessage()
		if err != nil {
			return true, err
		}
		conn.SetReadDeadline(time.Now().Add(readWait))
		delta, ok := s.convert(message)
		if !ok {
			continue
		}
		select {
		case s.source <- delta:
		case <-s.done:
			return true, nil
		}
	}
}

func (s *mayaraSource) keepAlive(conn *websocket.Conn, closed <-chan struct{}) {
	ticker := time.NewTicker(pingPeriod)
	defer ticker.Stop()
	for {
		select {
		case <-ticker.C:
			conn.WriteControl(websocket.PingMessage, nil, time.Now().Add(writeWait))
		case <-s.done:
			conn.Close()
			return
		case <-closed:
			return
		}
	}
}

// convert returns false when the message has nothing to pass on, e.g. the hello message
func (s *mayaraSource) convert(message []byte) (signalk.DeltaJson, bool) {
	received := streamDelta{}
	if err := json.Unmarshal(message, &received); err != nil {
		log.Printf("radar stream: %v", err)
		return signalk.DeltaJson{}, false
	}

	// mayara calls the own vessel vessels.self
	delta := signalk.DeltaJson{Context: ref.String(s.state.GetSelf())}
	for _, u := range received.Updates {
		update := signalk.DeltaJsonUpdatesElem{Timestamp: u.Timestamp}
		if update.Timestamp == nil {
			update.Timestamp = ref.UTCTimeStamp(time.Now())
		}
		update.Source = &signalk.Source{
			Type:  "signalk",
			Label: label,
		}
		for _, v := range u.Values {
			if hasPrefix(v.Path) {
				update.Values = append(update.Values, signalk.DeltaJsonUpdatesElemValuesElem{Path: v.Path, Value: v.Value})
			}
		}
		if len(update.Values) > 0 {
			delta.Updates = append(delta.Updates, update)
		}
	}
	return delta, len(delta.Updates) > 0
}

func hasPrefix(path string) bool {
	for _, prefix := range pathPrefixes {
		if strings.HasPrefix(path, prefix) {
			return true
		}
	}
	return false
}
