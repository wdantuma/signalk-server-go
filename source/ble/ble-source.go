package ble

import (
	"fmt"
	"math"
	"strconv"
	"time"

	"github.com/wdantuma/signalk-server-go/ref"
	"github.com/wdantuma/signalk-server-go/signalk"
	"github.com/wdantuma/signalk-server-go/signalkserver/state"
	"github.com/wdantuma/signalk-server-go/source/base"
	"tinygo.org/x/bluetooth"
)

type BleSource interface {
	Source() <-chan string
	Label() string
}

type bleSource struct {
	state     state.ServerState
	adapterId string
	source    chan signalk.DeltaJson
	running   bool
	sensors   chan bluetooth.ScanResult
	adapter   *bluetooth.Adapter
}

func NewBleSource(adapter string, state state.ServerState) (base.DeltaSource, error) {
	return &bleSource{adapterId: adapter, adapter: bluetooth.NewAdapter(adapter), sensors: make(chan bluetooth.ScanResult), source: make(chan signalk.DeltaJson), state: state}, nil
}

func (cd *bleSource) Source() <-chan signalk.DeltaJson {
	return cd.source
}

func (cd *bleSource) getDelta(source string) signalk.DeltaJson {
	delta := signalk.DeltaJson{}
	delta.Context = ref.String(cd.state.GetSelf())
	update := signalk.DeltaJsonUpdatesElem{}
	update.Timestamp = ref.UTCTimeStamp(time.Now()) // TODO get from source
	update.Source = &signalk.Source{
		Type:  "signalk",
		Label: source,
	}

	//update.Values = pgnConverter.Convert(update.Values)
	delta.Updates = append(delta.Updates, update)
	return delta
}

func (fs *bleSource) Start() error {
	if err := fs.adapter.Enable(); err != nil {
		return err
	}
	go func() {
		fmt.Printf("BLE %s scanning\n", fs.adapterId)
		err := fs.adapter.Scan(func(adapter *bluetooth.Adapter, device bluetooth.ScanResult) {
			if device.LocalName() == "Keel sensor" { //TODO lookup in supported devices
				fs.sensors <- device
			}
		})
		if err != nil {
			return
		}
	}()
	go func() {
		for v := range fs.sensors {
			conn, err := fs.adapter.Connect(v.Address, bluetooth.ConnectionParams{})
			if err != nil {
				return
			}
			services, _ := conn.DiscoverServices([]bluetooth.UUID{bluetooth.ServiceUUIDNordicUART})
			for _, s := range services {
				if s.UUID() == bluetooth.ServiceUUIDNordicUART {
					chars, err := s.DiscoverCharacteristics([]bluetooth.UUID{bluetooth.CharacteristicUUIDUARTTX})
					if err == nil && len(chars) > 0 {
						chars[0].EnableNotifications(func(buf []byte) {
							v, _ := strconv.Atoi(string(buf))
							n := math.Floor(float64(v) / 959.0 * 100)

							delta := fs.getDelta(fs.Label())
							meta := signalk.DeltaJsonUpdatesElemMetaElem{}
							meta.Path = "design.keel.angle"
							val := signalk.DeltaJsonUpdatesElemValuesElem{}
							val.Path = "design.keel.angle"
							val.Value = n
							delta.Updates[len(delta.Updates)-1].Meta = append(delta.Updates[len(delta.Updates)-1].Meta, meta)
							delta.Updates[len(delta.Updates)-1].Values = append(delta.Updates[len(delta.Updates)-1].Values, val)

							fs.source <- delta
						})
					}
				}
			}
		}
	}()
	return nil
}

func (fs *bleSource) Stop() {
	fs.running = false
	fs.adapter.StopScan()
}

func (p *bleSource) Label() string {
	return "BLE source"
}
