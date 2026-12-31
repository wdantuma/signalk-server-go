package pcap

import (
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/google/gopacket"
	"github.com/google/gopacket/layers"
	"github.com/google/gopacket/pcapgo"
	"github.com/wdantuma/signalk-server-go/converter/nmea0183"
	"github.com/wdantuma/signalk-server-go/store"
)

type testState struct{}

func (testState) GetName() string       { return "test" }
func (testState) GetVersion() string    { return "0" }
func (testState) GetSelf() string       { return "vessels.urn:mrn:imo:mmsi:244000138" }
func (testState) GetDebug() bool        { return false }
func (testState) SetMMSI(string)        {}
func (testState) GetStore() store.Store { return nil }

func ipPacket(t *testing.T, port layers.UDPPort, data string) []byte {
	t.Helper()
	ip := &layers.IPv4{Version: 4, TTL: 64, Protocol: layers.IPProtocolUDP, SrcIP: net.IP{192, 168, 1, 210}, DstIP: net.IP{192, 168, 1, 255}}
	udp := &layers.UDP{SrcPort: port, DstPort: port}
	udp.SetNetworkLayerForChecksum(ip)
	buffer := gopacket.NewSerializeBuffer()
	err := gopacket.SerializeLayers(buffer, gopacket.SerializeOptions{FixLengths: true, ComputeChecksums: true},
		&layers.Ethernet{SrcMAC: net.HardwareAddr{2, 0, 0, 0, 0, 1}, DstMAC: net.HardwareAddr{2, 0, 0, 0, 0, 2}, EthernetType: layers.EthernetTypeIPv4},
		ip, udp, gopacket.Payload(data))
	if err != nil {
		t.Fatal(err)
	}
	return buffer.Bytes()
}

func writeFile(t *testing.T, snaplen uint32, packets ...[]byte) string {
	t.Helper()
	name := filepath.Join(t.TempDir(), "test.pcap")
	file, err := os.Create(name)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	w := pcapgo.NewWriter(file)
	w.WriteFileHeader(snaplen, layers.LinkTypeEthernet)
	for _, packet := range packets {
		if err := w.WritePacket(gopacket.CaptureInfo{Timestamp: time.Unix(1, 0), CaptureLength: len(packet), Length: len(packet)}, packet); err != nil {
			t.Fatal(err)
		}
	}
	return name
}

func TestSource(t *testing.T) {
	const heading = "$HEHDT,180.0,T*26\r\n"
	converter, err := nmea0183.NewNmea0183ToSignalk(testState{})
	if err != nil {
		t.Fatal(err)
	}
	// packets larger than the declared 20 bytes, only the second is nmea
	file := writeFile(t, 20, ipPacket(t, 6678, "radar"), ipPacket(t, 10110, heading))
	source, err := NewPcapSource(file, converter)
	if err != nil {
		t.Fatal(err)
	}
	source.Start()
	defer source.Stop()
	// more than one, the file is repeated
	for i := 0; i < 3; i++ {
		select {
		case delta := <-source.Source():
			if path := delta.Updates[0].Values[0].Path; path != "navigation.headingTrue" {
				t.Errorf("got %s", path)
			}
		case <-time.After(5 * time.Second):
			t.Fatal("no delta received")
		}
	}
}

func TestInvalidFile(t *testing.T) {
	name := filepath.Join(t.TempDir(), "test.pcap")
	if _, err := NewPcapSource(name, nil); err == nil {
		t.Error("missing file accepted")
	}
	os.WriteFile(name, []byte("this is not a capture file at all"), 0600)
	if _, err := NewPcapSource(name, nil); err == nil {
		t.Error("invalid file accepted")
	}
}
