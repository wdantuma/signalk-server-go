package pcap

import (
	"log"
	"os"
	"path"
	"sync/atomic"
	"time"

	"github.com/adrianmo/go-nmea"
	"github.com/google/gopacket"
	"github.com/google/gopacket/ip4defrag"
	"github.com/google/gopacket/layers"
	"github.com/google/gopacket/pcapgo"
	"github.com/wdantuma/signalk-server-go/converter/nmea0183"
	"github.com/wdantuma/signalk-server-go/signalk"
	"github.com/wdantuma/signalk-server-go/source/base"
	nmea0183source "github.com/wdantuma/signalk-server-go/source/nmea0183"
)

// maxSnaplen is the largest packet that libpcap reads
const maxSnaplen = 262144

type pcapSource struct {
	rawSource chan nmea.Sentence
	source    <-chan signalk.DeltaJson
	file      string
	label     string
	running   atomic.Bool
	loop      bool
}

func NewPcapSource(file string, converter nmea0183.Nmea0183ToSignalk) (base.DeltaSource, error) {
	pcapSource := pcapSource{}
	if handle, _, err := openFile(file); err != nil {
		return nil, err
	} else {
		defer handle.Close()
		pcapSource.file = file
		pcapSource.label = path.Base(file)
		pcapSource.rawSource = make(chan nmea.Sentence)
		pcapSource.source = converter.Convert(pcapSource.label, pcapSource.rawSource)
		pcapSource.loop = true
		return &pcapSource, nil
	}
}

// openFile uses the reader of gopacket in Go, so that libpcap is not needed to build
func openFile(file string) (*os.File, *pcapgo.Reader, error) {
	handle, err := os.Open(file)
	if err != nil {
		return nil, nil, err
	}
	reader, err := pcapgo.NewReader(handle)
	if err != nil {
		handle.Close()
		return nil, nil, err
	}
	// some programs write larger packets than they declare in the file
	if reader.Snaplen() < maxSnaplen {
		reader.SetSnaplen(maxSnaplen)
	}
	return handle, reader, nil
}

func (cd *pcapSource) Source() <-chan signalk.DeltaJson {
	return cd.source
}

func (cd *pcapSource) Label() string {
	return cd.label
}

func (p *pcapSource) Start() error {
	p.running.Store(true)
	go func() {
		if p.loop {
			for p.running.Load() && p.loop {
				p.processFile()
			}
		} else {
			p.processFile()
		}
		p.Stop()
	}()
	return nil
}

func (p *pcapSource) Stop() {
	p.running.Store(false)
}

func (p *pcapSource) processFile() {
	n := 0
	handle, reader, err := openFile(p.file)
	if err != nil {
		log.Printf("%s: %v", p.label, err)
		p.running.Store(false)
		return
	}
	defer handle.Close()
	packetSource := gopacket.NewPacketSource(reader, reader.LinkType())
	defragger := ip4defrag.NewIPv4Defragmenter()
	var prevTimestamp time.Time = time.Time{}
	for packet := range packetSource.Packets() {
		n++
		ip4Layer := packet.Layer(layers.LayerTypeIPv4)
		if ip4Layer == nil {
			continue
		}
		ip4 := ip4Layer.(*layers.IPv4)
		l := ip4.Length

		newip4, err := defragger.DefragIPv4(ip4)
		if err != nil {
			log.Fatalln("Error while de-fragmenting", err)
		} else if newip4 == nil {
			continue // packet fragment, we don't have whole packet yet.
		}
		if newip4.Length != l {
			pb, ok := packet.(gopacket.PacketBuilder)
			if !ok {
				panic("Not a PacketBuilder")
			}
			nextDecoder := newip4.NextLayerType()
			nextDecoder.Decode(newip4.Payload, pb)
		}
		if !prevTimestamp.Equal(time.Time{}) {
			duration := packet.Metadata().Timestamp.Sub(prevTimestamp)
			time.Sleep(duration)
		}
		prevTimestamp = packet.Metadata().Timestamp
		if !p.running.Load() {
			break
		}
		p.handlePacket(packet)
	}
}

func (p *pcapSource) handlePacket(packet gopacket.Packet) {

	ipLayer := packet.Layer(layers.LayerTypeIPv4)
	udpLayer := packet.Layer(layers.LayerTypeUDP)

	if ipLayer != nil && udpLayer != nil {
		dstPort := udpLayer.(*layers.UDP).DstPort

		if dstPort == 10110 {
			sentence, err := nmea0183source.Parse(string(udpLayer.LayerPayload()))
			if err == nil {
				p.rawSource <- sentence
			}
		}
	}
}
