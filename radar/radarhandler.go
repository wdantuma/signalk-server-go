package radar

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strings"
)

// radarHandler serves the Signal K radar API by forwarding it to a mayara-server,
// which serves the same paths, including the spokes websocket.
type radarHandler struct {
	proxy   *httputil.ReverseProxy
	control bool
}

// ParseUrl parses the base url of a mayara-server, e.g. http://127.0.0.1:6502
func ParseUrl(rawUrl string) (*url.URL, error) {
	u, err := url.Parse(rawUrl)
	if err != nil {
		return nil, err
	}
	if (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, fmt.Errorf("radar url %q should look like http://host:port", rawUrl)
	}
	return u, nil
}

// NewRadarHandler forwards to the mayara-server at target. Requests that change
// the radar are refused unless control is set, as this server has no access control.
func NewRadarHandler(target *url.URL, control bool) *radarHandler {
	proxy := &httputil.ReverseProxy{
		Rewrite: func(r *httputil.ProxyRequest) {
			r.SetURL(target)
			r.SetXForwarded()
		},
		ModifyResponse: func(r *http.Response) error {
			// this server sets its own CORS headers, browsers reject duplicates
			for name := range r.Header {
				if strings.HasPrefix(name, "Access-Control-") {
					r.Header.Del(name)
				}
			}
			return nil
		},
		ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
			log.Printf("radar: %v", err)
			writeFailed(w, http.StatusBadGateway, "Radar server not reachable")
		},
	}
	return &radarHandler{proxy: proxy, control: control}
}

func (s *radarHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if !s.control && r.Method != http.MethodGet && r.Method != http.MethodHead {
		writeFailed(w, http.StatusForbidden, "Radar control is not enabled")
		return
	}
	s.proxy.ServeHTTP(w, r)
}

func writeFailed(w http.ResponseWriter, statusCode int, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(statusCode)
	json.NewEncoder(w).Encode(map[string]interface{}{
		"state":      "FAILED",
		"statusCode": statusCode,
		"message":    message,
	})
}
