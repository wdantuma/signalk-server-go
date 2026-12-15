package signalk

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// TestRoundTrip decodes the samples and valid test documents of the
// specification into the generated types, encodes them again and checks that
// no data was lost or changed on the way.
func TestRoundTrip(t *testing.T) {
	cases := []struct {
		glob string
		new  func() any
	}{
		{"../../samples/full/*.json", func() any { return new(SignalK) }},
		{"../../test/data/full-valid/*.json", func() any { return new(SignalK) }},
		{"../../test/data/vessel-valid/*.json", func() any { return new(Vessel) }},
		{"../../samples/delta/*.json", func() any { return new(Delta) }},
		{"../../test/data/delta-valid/*.json", func() any { return new(Delta) }},
		{"../../samples/hello/*.json", func() any { return new(Hello) }},
		{"../../test/data/hello-valid/*.json", func() any { return new(Hello) }},
		{"../../samples/discovery/discovery.json", func() any { return new(Discovery) }},
		{"../../test/data/discovery-valid/*.json", func() any { return new(Discovery) }},
		{"../../samples/put/*.json", func() any { return new(PutMessage) }},
		{"../../test/data/put-valid/*.json", func() any { return new(PutMessage) }},
		{"../../test/data/get-valid/*.json", func() any { return new(GetMessage) }},
		{"../../samples/subscribe/*.json", func() any { return new(SubscribeMessage) }},
		{"../../test/data/subscribe-valid/*.json", func() any { return new(SubscribeMessage) }},
		{"../../samples/unsubscribe/*.json", func() any { return new(UnsubscribeMessage) }},
		{"../../test/data/unsubscribe-valid/*.json", func() any { return new(UnsubscribeMessage) }},
		{"../../test/data/auth-valid/*.json", func() any { return new(AuthMessage) }},
	}
	for _, c := range cases {
		files, err := filepath.Glob(c.glob)
		if err != nil {
			t.Fatal(err)
		}
		if len(files) == 0 {
			t.Errorf("no files match %s", c.glob)
		}
		for _, f := range files {
			t.Run(filepath.Join(filepath.Base(filepath.Dir(f)), filepath.Base(f)), func(t *testing.T) {
				if reason, ok := skip[filepath.ToSlash(f)]; ok {
					t.Skip(reason)
				}
				data, err := os.ReadFile(f)
				if err != nil {
					t.Fatal(err)
				}
				v := c.new()
				dec := json.NewDecoder(bytes.NewReader(data))
				dec.DisallowUnknownFields()
				if err := dec.Decode(v); err != nil {
					t.Fatalf("decode: %v", err)
				}
				out, err := json.Marshal(v)
				if err != nil {
					t.Fatalf("encode: %v", err)
				}
				var want, got any
				if err := json.Unmarshal(data, &want); err != nil {
					t.Fatal(err)
				}
				if err := json.Unmarshal(out, &got); err != nil {
					t.Fatal(err)
				}
				// an optional member set to null is decoded as absent, while
				// a required one, such as the value in a delta, stays null
				want, got = dropNulls(want), dropNulls(got)
				if !reflect.DeepEqual(want, got) {
					t.Errorf("round trip changed the document\nwant: %s\ngot:  %s", mustJSON(want), out)
				}
			})
		}
	}
}

var skip = map[string]string{
	"../../test/data/vessel-valid/tanks-sample.json": "the document has the key liveWell twice",
}

func dropNulls(v any) any {
	switch v := v.(type) {
	case map[string]any:
		for k, x := range v {
			if x == nil {
				delete(v, k)
				continue
			}
			v[k] = dropNulls(x)
		}
	case []any:
		for i, x := range v {
			v[i] = dropNulls(x)
		}
	}
	return v
}

func mustJSON(v any) []byte {
	b, _ := json.Marshal(v)
	return b
}
