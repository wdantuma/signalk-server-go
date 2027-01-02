package setup

import (
	"bytes"
	"context"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"
)

func TestChunks(t *testing.T) {
	for _, n := range []int{1, 19, 20, 38, 39, 500, maxMessage} {
		message := bytes.Repeat([]byte{7}, n)
		var a assembler
		a.add([]byte{5, 1, 2}) // the rest of something else
		var got []byte
		for _, chunk := range chunks(message) {
			if got != nil || len(chunk) > chunkSize {
				t.Fatalf("%d bytes: wrong chunks", n)
			}
			got = a.add(chunk)
		}
		if !bytes.Equal(got, message) {
			t.Errorf("%d bytes became %d", n, len(got))
		}
	}

	var a assembler
	c := chunks(bytes.Repeat([]byte{7}, 50))
	if a.add(c[0]) != nil || a.add(c[2]) != nil || a.add(c[1]) != nil || a.add(c[2]) != nil {
		t.Error("accepted chunks in the wrong order")
	}
	for _, chunk := range chunks(make([]byte, maxMessage+1)) {
		if a.add(chunk) != nil {
			t.Error("accepted a message that is too long")
		}
	}
}

// The app has the same test
func TestKnownExchange(t *testing.T) {
	private, _ := ecdh.X25519().NewPrivateKey(bytes.Repeat([]byte{1}, 32))
	app, _ := ecdh.X25519().NewPrivateKey(bytes.Repeat([]byte{2}, 32))
	s, err := newSession(private, app.PublicKey().Bytes())
	if err != nil {
		t.Fatal(err)
	}
	s.encrypt([]byte("first"))
	if got := hex.EncodeToString(s.encrypt([]byte("to the app"))); got != knownToApp {
		t.Errorf("to the app %s", got)
	}
	record, _ := hex.DecodeString(knownToDevice)
	if text, err := s.decrypt(record[1:]); err != nil || string(text) != "to the device" {
		t.Errorf("from the app %q, %v", text, err)
	}
}

const (
	knownToApp    = "02af265d2253efea4dcc027bb1f1dcf1b3cedf8c7527504030b484"
	knownToDevice = "02747ac5ad6ddb19b2c6e817c019c38c7329115e9e80504baa1d7e34905a"
)

type fakeNetwork struct{ passwords []string }

func (f *fakeNetwork) scan(context.Context) ([]Network, error) {
	return []Network{{Ssid: "boat", Signal: 80, Security: Psk}}, nil
}

func (f *fakeNetwork) connect(_ context.Context, ssid string, password string) (*Connected, error) {
	f.passwords = append(f.passwords, password)
	if password != "right password" {
		return nil, errors.New("is the password right?")
	}
	return &Connected{Address: "192.168.8.20/24", Ethernet: "192.168.1.1/24"}, nil
}

type fakeSystem struct {
	settings Settings
	applied  []Settings
	blinking bool
}

func (f *fakeSystem) current() (Settings, error) { return f.settings, nil }

func (f *fakeSystem) setHostname(_ context.Context, hostname string) error {
	f.settings.Hostname = hostname
	return nil
}

func (f *fakeSystem) apply(_ context.Context, settings Settings) error {
	f.applied = append(f.applied, settings)
	return nil
}

// phone is the side of the app
type phone struct {
	t                    *testing.T
	toDevice             chan []byte
	fromDevice           chan []byte
	assembler            assembler
	open, seal           cipher.AEAD
	openCount, sealCount uint64
}

func (p *phone) send(message []byte) {
	for _, chunk := range chunks(message) {
		p.toDevice <- chunk
	}
}

func (p *phone) receive() []byte {
	p.t.Helper()
	for {
		select {
		case chunk := <-p.fromDevice:
			if message := p.assembler.add(chunk); message != nil {
				return message
			}
		case <-time.After(5 * time.Second):
			p.t.Fatal("no answer")
		}
	}
}

func (p *phone) hello() (phoneReply, error) {
	p.t.Helper()
	private, _ := ecdh.X25519().GenerateKey(rand.Reader)
	p.send(append([]byte{kindHello}, private.PublicKey().Bytes()...))
	hello := p.receive()
	if hello[0] != kindHello {
		p.t.Fatalf("got %x", hello)
	}
	// The same keys as the device, the other way around
	device, _ := ecdh.X25519().NewPublicKey(hello[1:])
	p.open, p.seal = phoneKeys(private, device)
	p.openCount, p.sealCount = 0, 0
	return p.reply()
}

// phoneReply has the networks as they are sent
type phoneReply struct {
	reply
	Networks json.RawMessage `json:"networks"`
}

func (p *phone) reply() (phoneReply, error) {
	p.t.Helper()
	var r phoneReply
	message := p.receive()
	text, err := p.open.Open(nil, nonce(&p.openCount), message[1:], nil)
	if err != nil {
		return r, err
	}
	if err := json.Unmarshal(text, &r); err != nil {
		p.t.Fatal(err)
	}
	return r, nil
}

func (p *phone) record(r request) []byte {
	text, _ := json.Marshal(r)
	return p.seal.Seal([]byte{kindRecord}, nonce(&p.sealCount), text, nil)
}

func startDevice(t *testing.T) (*phone, *fakeNetwork, *fakeSystem, *int, <-chan error) {
	p := &phone{t: t, toDevice: make(chan []byte, 1000), fromDevice: make(chan []byte, 1000)}
	network := &fakeNetwork{}
	system := &fakeSystem{settings: Settings{Hostname: "signalk", Mmsi: "111111111"}}
	done := new(int)
	d := &device{port: 3000, system: system, network: network,
		blink: func(on bool) { system.blinking = on },
		done:  func() error { *done++; return nil },
		send:  func(chunk []byte) error { p.fromDevice <- chunk; return nil },
	}
	result := make(chan error, 1)
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	go func() { result <- d.serve(ctx, p.toDevice, nil) }()
	return p, network, system, done, result
}

func TestSetup(t *testing.T) {
	p, network, system, done, result := startDevice(t)
	if r, err := p.hello(); err != nil || r.Type != "ready" || *r.Settings != system.settings {
		t.Fatalf("got %+v, %v", r, err)
	}
	if !system.blinking {
		t.Error("the light does not blink")
	}
	p.send(p.record(request{Type: "networks"}))
	if r, err := p.reply(); err != nil || r.Type != "networks" || string(r.Networks) != `[{"ssid":"boat","signal":80,"security":"psk"}]` {
		t.Fatalf("got %+v, %v", r, err)
	}
	settings := Settings{Hostname: "myboat", Mmsi: "244810236", LoginPassword: "login password"}
	p.send(p.record(request{Type: "connect", Ssid: "boat", Password: "right password", Settings: Settings{Hostname: "my boat"}}))
	if r, err := p.reply(); err != nil || r.Type != "error" || len(network.passwords) != 0 {
		t.Fatalf("got %+v, %v", r, err)
	}
	p.send(p.record(request{Type: "connect", Ssid: "boat", Password: "wrong password", Settings: settings}))
	if r, err := p.reply(); err != nil || r.Type != "error" || *done != 0 || len(system.applied) != 0 || system.settings.Hostname != "signalk" || system.blinking {
		t.Fatalf("got %+v, %v", r, err)
	}
	record := p.record(request{Type: "connect", Ssid: "boat", Password: "right password", Settings: settings})
	if bytes.Contains(record, []byte("password")) {
		t.Error("the password is not encrypted")
	}
	p.send(record)
	if r, err := p.reply(); err != nil || r.Type != "connected" || r.Result.Ethernet != "192.168.1.1/24" || r.Result.Url != "http://myboat.local:3000" {
		t.Fatalf("got %+v, %v", r, err)
	}
	if err := <-result; err != nil || *done != 1 || len(network.passwords) != 2 || len(system.applied) != 1 || system.applied[0] != settings {
		t.Errorf("ended with %v, done %d, passwords %v", err, *done, network.passwords)
	}
}

func TestExpires(t *testing.T) {
	expired := make(chan time.Time, 1)
	expired <- time.Now()
	if err := (&device{}).serve(context.Background(), nil, expired); err != ErrExpired {
		t.Errorf("got %v", err)
	}
}

func TestRefused(t *testing.T) {
	p, network, _, _, _ := startDevice(t)
	connect := request{Type: "connect", Ssid: "boat", Password: "right password", Settings: Settings{Hostname: "myboat"}}

	// A record that was changed
	p.hello()
	record := p.record(connect)
	record[len(record)-1] ^= 1
	p.send(record)
	// The session is gone after that
	p.sealCount = 0
	p.send(p.record(connect))
	// A record that is repeated
	p.hello()
	record = p.record(request{Type: "networks"})
	p.send(record)
	p.reply()
	p.send(record)
	// A record of an earlier session, and a key without a secret
	p.hello()
	p.send(record)
	p.send(make([]byte, 33))
	p.send(append([]byte{kindHello}, make([]byte, 32)...))
	p.send([]byte{kindRecord})

	if r, err := p.hello(); err != nil || r.Type != "ready" {
		t.Errorf("no new session: %+v, %v", r, err)
	}
	if len(network.passwords) != 0 {
		t.Errorf("connected with %s", strings.Join(network.passwords, ", "))
	}
}

func phoneKeys(private *ecdh.PrivateKey, device *ecdh.PublicKey) (open cipher.AEAD, seal cipher.AEAD) {
	shared, err := private.ECDH(device)
	if err != nil {
		panic(err)
	}
	info := keyInfo + string(private.PublicKey().Bytes()) + string(device.Bytes())
	keys, err := hkdf.Key(sha256.New, shared, nil, info, 64)
	if err != nil {
		panic(err)
	}
	seal, _ = newGCM(keys[:32])
	open, _ = newGCM(keys[32:])
	return open, seal
}
