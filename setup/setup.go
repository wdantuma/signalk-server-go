// Package setup configures a Raspberry Pi with the image from rpi/build-image.sh
// over Bluetooth LE. The app for it is in setup-app.
package setup

import (
	"context"
	"crypto/ecdh"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"net/netip"
	"os"
	"path/filepath"
	"time"

	"github.com/godbus/dbus/v5"
	"tinygo.org/x/bluetooth"
)

const (
	// PendingFile is there as long as the setup has to be done, the systemd unit
	// looks at it
	PendingFile = "/var/lib/signalk-setup/pending"

	setupTime = 15 * time.Minute

	maxName = 26 // what fits in an advertisement
)

var (
	serviceUUID = mustParseUUID("5a1e0001-7c3d-4f0e-9b52-6d1f0c8a4e27")
	// written by the app
	requestUUID = mustParseUUID("5a1e0002-7c3d-4f0e-9b52-6d1f0c8a4e27")
	// notifies the app
	replyUUID = mustParseUUID("5a1e0003-7c3d-4f0e-9b52-6d1f0c8a4e27")
)

func mustParseUUID(s string) bluetooth.UUID {
	uuid, err := bluetooth.ParseUUID(s)
	if err != nil {
		panic(err)
	}
	return uuid
}

type Options struct {
	Adapter  string // Bluetooth adapter, e.g. hci0
	Port     int    // of the Signal K server
	Ethernet string // preferred address of the cabled network, e.g. 192.168.1.1/24
}

// ErrExpired is returned when the setup was not done in time
var ErrExpired = errors.New("the time for the setup is over")

// Run returns when the network has been configured or the time is over
func Run(ctx context.Context, options Options) error {
	var ethernet netip.Prefix
	if options.Ethernet != "" {
		var err error
		if ethernet, err = netip.ParsePrefix(options.Ethernet); err != nil {
			return err
		}
	}
	system := &system{run: runCommand}
	settings, err := system.current()
	if err != nil {
		return err
	}

	adapter := bluetooth.NewAdapter(options.Adapter)
	if err := adapter.Enable(); err != nil {
		return err
	}
	// The app can only connect while the adapter is discoverable, which by
	// default ends after three minutes
	if err := setProperties(options.Adapter, property{"Powered", true}, property{"DiscoverableTimeout", uint32(0)}); err != nil {
		return err
	}

	light := startLight(activityLight)
	defer light.stop()
	// Only blink for this connection, not when the user looks for another one
	adapter.SetConnectHandler(func(_ bluetooth.Device, connected bool) {
		if !connected {
			light.blink(false)
		}
	})

	received := make(chan []byte, 1024)
	var replies bluetooth.Characteristic
	d := &device{
		port:    options.Port,
		system:  system,
		network: newNetwork(ethernet),
		blink:   light.blink,
		done:    func() error { return finish(PendingFile) },
		send: func(chunk []byte) error {
			_, err := replies.Write(chunk)
			return err
		},
	}
	err = adapter.AddService(&bluetooth.Service{
		UUID: serviceUUID,
		Characteristics: []bluetooth.CharacteristicConfig{
			{
				UUID:  requestUUID,
				Flags: bluetooth.CharacteristicWritePermission,
				WriteEvent: func(_ bluetooth.Connection, _ int, value []byte) {
					select {
					case received <- append([]byte(nil), value...):
					default: // more than one app or a broken one
					}
				},
			},
			{
				Handle: &replies,
				UUID:   replyUUID,
				Flags:  bluetooth.CharacteristicNotifyPermission,
			},
		},
	})
	if err != nil {
		return err
	}
	advertisement := adapter.DefaultAdvertisement()
	err = advertisement.Configure(bluetooth.AdvertisementOptions{
		LocalName:    settings.Hostname[:min(len(settings.Hostname), maxName)],
		ServiceUUIDs: []bluetooth.UUID{serviceUUID},
	})
	if err != nil {
		return err
	}
	if err := advertisement.Start(); err != nil {
		return err
	}
	log.Printf("Waiting %v for the setup app on Bluetooth %s", setupTime, options.Adapter)

	err = d.serve(ctx, received, time.After(setupTime))
	if err == nil {
		// Give the last reply the time to get to the app
		time.Sleep(3 * time.Second)
	}
	// Nobody can connect after this
	if err := advertisement.Stop(); err != nil {
		log.Println(err)
	}
	if err := setProperties(options.Adapter, property{"Discoverable", false}); err != nil {
		log.Println(err)
	}
	return err
}

type property struct {
	name  string
	value any
}

func setProperties(adapter string, properties ...property) error {
	bus, err := dbus.SystemBus()
	if err != nil {
		return err
	}
	object := bus.Object("org.bluez", dbus.ObjectPath("/org/bluez/"+adapter))
	for _, p := range properties {
		if err := object.SetProperty("org.bluez.Adapter1."+p.name, dbus.MakeVariant(p.value)); err != nil {
			return fmt.Errorf("bluetooth %s: %w", p.name, err)
		}
	}
	return nil
}

// finish makes this the last time, from now on the server starts as usual
func finish(pending string) error {
	if err := os.Remove(pending); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return syncDir(filepath.Dir(pending))
}

type settingsConfigurer interface {
	current() (Settings, error)
	setHostname(ctx context.Context, hostname string) error
	apply(ctx context.Context, settings Settings) error
}

type networkConfigurer interface {
	scan(ctx context.Context) ([]Network, error)
	connect(ctx context.Context, ssid string, password string) (*Connected, error)
}

// device is the side of the Raspberry Pi in the protocol
type device struct {
	port    int
	system  settingsConfigurer
	network networkConfigurer
	blink   func(on bool) // the light
	done    func() error
	send    func(chunk []byte) error

	assembler assembler
	session   *session
}

// serve handles the chunks from the app until the network has been configured. A
// request that has been started is not stopped when the time expires.
func (d *device) serve(ctx context.Context, received <-chan []byte, expired <-chan time.Time) error {
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-expired:
			return ErrExpired
		case chunk := <-received:
			message := d.assembler.add(chunk)
			if message == nil {
				continue
			}
			finished, err := d.handle(ctx, message)
			if err != nil {
				// The app has to start again with a hello
				d.session = nil
				log.Printf("Setup: %v", err)
			}
			if finished {
				return nil
			}
		}
	}
}

func (d *device) handle(ctx context.Context, message []byte) (finished bool, err error) {
	switch message[0] {
	case kindHello:
		private, err := ecdh.X25519().GenerateKey(rand.Reader)
		if err != nil {
			return false, err
		}
		if d.session, err = newSession(private, message[1:]); err != nil {
			return false, err
		}
		if err := d.sendMessage(append([]byte{kindHello}, private.PublicKey().Bytes()...)); err != nil {
			return false, err
		}
		settings, err := d.system.current()
		if err != nil {
			return false, err
		}
		d.blink(true)
		return false, d.reply(reply{Type: "ready", Settings: &settings})
	case kindRecord:
		if d.session == nil {
			return false, errProtocol
		}
		text, err := d.session.decrypt(message[1:])
		if err != nil {
			return false, err
		}
		var r request
		if err := json.Unmarshal(text, &r); err != nil {
			return false, errProtocol
		}
		return d.request(ctx, r)
	}
	return false, errProtocol
}

func (d *device) request(ctx context.Context, r request) (finished bool, err error) {
	d.blink(false) // the user goes on, so has seen it
	switch r.Type {
	case "networks":
		ctx, cancel := context.WithTimeout(ctx, scanTimeout)
		defer cancel()
		networks, err := d.network.scan(ctx)
		if err != nil {
			return false, d.reply(reply{Type: "error", Error: err.Error()})
		}
		return false, d.reply(reply{Type: "networks", Networks: networks})
	case "connect":
		ctx, cancel := context.WithTimeout(ctx, connectTimeout)
		defer cancel()
		connected, err := d.connect(ctx, r)
		if err != nil {
			log.Printf("Setup: %v", err)
			return false, d.reply(reply{Type: "error", Error: err.Error()})
		}
		// Also when the app is gone
		return true, d.reply(reply{Type: "connected", Result: connected})
	}
	return false, errProtocol
}

func (d *device) connect(ctx context.Context, r request) (*Connected, error) {
	if err := r.Settings.validate(); err != nil {
		return nil, err
	}
	before, err := d.system.current()
	if err != nil {
		return nil, err
	}
	if err := d.system.setHostname(ctx, r.Hostname); err != nil {
		return nil, err
	}
	connected, err := d.network.connect(ctx, r.Ssid, r.Password)
	if err != nil {
		if err := d.system.setHostname(context.WithoutCancel(ctx), before.Hostname); err != nil {
			log.Println(err)
		}
		return nil, err
	}
	if err := d.system.apply(ctx, r.Settings); err != nil {
		return nil, err
	}
	connected.Url = fmt.Sprintf("http://%s.local:%d", r.Hostname, d.port)
	return connected, d.done()
}

func (d *device) reply(r reply) error {
	text, err := json.Marshal(r)
	if err != nil {
		return err
	}
	return d.sendMessage(d.session.encrypt(text))
}

func (d *device) sendMessage(message []byte) error {
	for _, chunk := range chunks(message) {
		if err := d.send(chunk); err != nil {
			return err
		}
	}
	return nil
}
