package radar

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gorilla/websocket"
)

const radarsPath = "/signalk/v2/api/vessels/self/radars"

func newProxy(t *testing.T, target string, control bool) *httptest.Server {
	t.Helper()
	u, err := ParseUrl(target)
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(NewRadarHandler(u, control))
	t.Cleanup(server.Close)
	return server
}

func do(t *testing.T, method string, url string) *http.Response {
	t.Helper()
	req, _ := http.NewRequest(method, url, strings.NewReader(`{"value":2}`))
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	return resp
}

func TestForwardAndControl(t *testing.T) {
	var got []string
	mayara := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = append(got, r.Method+" "+r.URL.Path)
		w.Header().Set("Access-Control-Allow-Origin", "*")
	}))
	defer mayara.Close()

	readOnly := newProxy(t, mayara.URL, false)
	resp := do(t, http.MethodGet, readOnly.URL+radarsPath)
	if resp.StatusCode != http.StatusOK || resp.Header.Get("Access-Control-Allow-Origin") != "" {
		t.Errorf("GET gave %d with headers %v", resp.StatusCode, resp.Header)
	}
	for _, method := range []string{http.MethodPut, http.MethodPost, http.MethodDelete} {
		if resp := do(t, method, readOnly.URL+radarsPath+"/r/controls/power"); resp.StatusCode != http.StatusForbidden {
			t.Errorf("%s gave %d while read only", method, resp.StatusCode)
		}
	}
	if len(got) != 1 || got[0] != "GET "+radarsPath {
		t.Errorf("mayara received %v", got)
	}

	control := newProxy(t, mayara.URL, true)
	if resp := do(t, http.MethodPut, control.URL+radarsPath+"/r/controls/power"); resp.StatusCode != http.StatusOK {
		t.Errorf("PUT gave %d with control enabled", resp.StatusCode)
	}
}

func TestSpokesWebsocket(t *testing.T) {
	upgrader := websocket.Upgrader{}
	mayara := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer conn.Close()
		conn.WriteMessage(websocket.BinaryMessage, []byte{1, 2, 3})
	}))
	defer mayara.Close()

	proxy := newProxy(t, mayara.URL, false)
	conn, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(proxy.URL, "http")+radarsPath+"/r/spokes", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	kind, data, err := conn.ReadMessage()
	if err != nil || kind != websocket.BinaryMessage || string(data) != "\x01\x02\x03" {
		t.Errorf("got %d %v %v", kind, data, err)
	}
}

func TestNotReachable(t *testing.T) {
	mayara := httptest.NewServer(http.NotFoundHandler())
	mayara.Close()
	if resp := do(t, http.MethodGet, newProxy(t, mayara.URL, false).URL+radarsPath); resp.StatusCode != http.StatusBadGateway {
		t.Errorf("got %d", resp.StatusCode)
	}
}

func TestParseUrl(t *testing.T) {
	for _, bad := range []string{"", "127.0.0.1:6502", "localhost:6502", "ws://127.0.0.1:6502"} {
		if _, err := ParseUrl(bad); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
}
