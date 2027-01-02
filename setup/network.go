package setup

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"net"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

const (
	scanTimeout    = 30 * time.Second
	connectTimeout = 100 * time.Second

	wifiInterface = "wlan0"

	connections  = "/etc/NetworkManager/system-connections/"
	wifiFile     = connections + "wifi.nmconnection"
	ethernetFile = connections + "ethernet.nmconnection"
	dhcpFile     = "/etc/dnsmasq-ethernet.conf"
	// the files for the cabled network, without the addresses
	templates = "/opt/signalk-server-go/setup/"

	maxNetworks = 20
)

// The cabled network gets the first of these that does not overlap the WiFi
var ethernetAddresses = []netip.Prefix{
	netip.MustParsePrefix("192.168.1.1/24"),
	netip.MustParsePrefix("192.168.2.1/24"),
	netip.MustParsePrefix("10.10.10.1/24"),
}

// Security of a WiFi network. When there are more access points with the same
// name the highest one is used, so that one without a password does not replace
// a secured one.
type Security int

const (
	Open Security = iota
	Unsupported
	Sae
	Psk
)

var securityNames = [...]string{"open", "unsupported", "sae", "psk"}

func (s Security) MarshalText() ([]byte, error) {
	return []byte(securityNames[s]), nil
}

type Network struct {
	Ssid     string   `json:"ssid"`
	Signal   int      `json:"signal"`
	Security Security `json:"security"`
}

// Connected is what the user needs to know afterwards
type Connected struct {
	Address  string `json:"address"`  // on the WiFi
	Ethernet string `json:"ethernet"` // on the cabled network
	Url      string `json:"url"`      // of the Signal K server
}

// network configures NetworkManager and the DHCP server
type network struct {
	root      string       // of the file system, for the tests
	ethernet  netip.Prefix // preferred address, may be invalid
	nmcli     func(ctx context.Context, args ...string) (string, error)
	addresses func() ([]netip.Prefix, error)
	found     []Network
}

func newNetwork(ethernet netip.Prefix) *network {
	return &network{ethernet: ethernet, nmcli: nmcli, addresses: wifiAddresses}
}

func nmcli(ctx context.Context, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, "nmcli", args...)
	cmd.Env = append(os.Environ(), "LC_ALL=C.UTF-8")
	out, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("%w: %s", err, strings.TrimSpace(string(out)))
	}
	return string(out), nil
}

func wifiAddresses() ([]netip.Prefix, error) {
	i, err := net.InterfaceByName(wifiInterface)
	if err != nil {
		return nil, err
	}
	addrs, err := i.Addrs()
	if err != nil {
		return nil, err
	}
	var result []netip.Prefix
	for _, a := range addrs {
		if p, err := netip.ParsePrefix(a.String()); err == nil && p.Addr().Is4() && !p.Addr().IsLinkLocalUnicast() {
			result = append(result, p)
		}
	}
	return result, nil
}

// scan returns the WiFi networks, the strongest one first
func (n *network) scan(ctx context.Context) ([]Network, error) {
	out, err := n.nmcli(ctx, "-t", "-f", "SSID-HEX,SIGNAL,SECURITY", "device", "wifi", "list", "ifname", wifiInterface, "--rescan", "yes")
	if err != nil {
		log.Printf("WiFi scan: %v", err)
		return nil, errors.New("could not search for WiFi networks")
	}
	n.found = parseNetworks(out)
	return n.found, nil
}

func parseNetworks(out string) []Network {
	networks := map[string]Network{}
	for line := range strings.Lines(out) {
		fields := strings.Split(strings.TrimSpace(line), ":")
		if len(fields) != 3 {
			continue
		}
		// Hidden networks have no name, and a name that is not text can not be shown
		ssid, err := hex.DecodeString(fields[0])
		if err != nil || len(ssid) == 0 || !utf8.Valid(ssid) || strings.ContainsFunc(string(ssid), unicode.IsControl) {
			continue
		}
		signal, _ := strconv.Atoi(fields[1])
		found := Network{Ssid: string(ssid), Signal: signal, Security: parseSecurity(fields[2])}
		if other, ok := networks[found.Ssid]; ok {
			found.Signal = max(found.Signal, other.Signal)
			found.Security = max(found.Security, other.Security)
		}
		networks[found.Ssid] = found
	}
	result := make([]Network, 0, len(networks))
	for _, found := range networks {
		result = append(result, found)
	}
	sort.Slice(result, func(i, j int) bool {
		if result[i].Signal != result[j].Signal {
			return result[i].Signal > result[j].Signal
		}
		return result[i].Ssid < result[j].Ssid
	})
	return result[:min(len(result), maxNetworks)]
}

func parseSecurity(s string) Security {
	switch {
	case s == "" || s == "--":
		return Open
	case strings.Contains(s, "802.1X"):
		return Unsupported
	case strings.Contains(s, "WPA1") || strings.Contains(s, "WPA2"):
		return Psk
	case strings.Contains(s, "WPA3"):
		return Sae
	}
	return Unsupported // WEP, OWE
}

// connect joins the WiFi network and then configures the cabled network
func (n *network) connect(ctx context.Context, ssid string, password string) (*Connected, error) {
	security := Unsupported
	for _, found := range n.found {
		if found.Ssid == ssid {
			security = found.Security
		}
	}
	profile, err := wifiProfile(ssid, password, security)
	if err != nil {
		return nil, err
	}
	before, err := os.ReadFile(n.root + wifiFile)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	// In a file, as an argument of nmcli other users could see the password
	if err := writeFile(n.root+wifiFile, profile, 0600); err != nil {
		return nil, err
	}
	connected, err := n.activate(ctx)
	if err != nil {
		n.restore(ctx, string(before))
		return nil, err
	}
	return connected, nil
}

// restore goes back to the WiFi from before an attempt that failed, if there was one
func (n *network) restore(ctx context.Context, before string) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	if before == "" {
		if _, err := n.nmcli(ctx, "connection", "delete", "id", "wifi"); err != nil {
			log.Printf("WiFi remove: %v", err)
		}
		if err := os.Remove(n.root + wifiFile); err != nil && !errors.Is(err, fs.ErrNotExist) {
			log.Printf("WiFi remove: %v", err)
		}
		return
	}
	err := writeFile(n.root+wifiFile, before, 0600)
	if err == nil {
		_, err = n.nmcli(ctx, "connection", "load", wifiFile)
	}
	if err == nil {
		_, err = n.nmcli(ctx, "--wait", "0", "connection", "up", "id", "wifi")
	}
	if err != nil {
		log.Printf("WiFi restore: %v", err)
	}
}

func (n *network) activate(ctx context.Context) (*Connected, error) {
	if _, err := n.nmcli(ctx, "connection", "load", wifiFile); err != nil {
		log.Printf("WiFi load: %v", err)
		return nil, errors.New("could not save the WiFi settings")
	}
	if _, err := n.nmcli(ctx, "--wait", "60", "connection", "up", "id", "wifi"); err != nil {
		log.Printf("WiFi connect: %v", err)
		if strings.Contains(err.Error(), "Secrets were required") {
			return nil, errors.New("could not connect, is the password right?")
		}
		return nil, errors.New("could not connect to the WiFi network")
	}
	wifi, err := n.addresses()
	if err != nil {
		return nil, err
	}
	if len(wifi) == 0 {
		return nil, errors.New("the WiFi network gave no address")
	}
	ethernet, err := n.configureEthernet(ctx, wifi)
	if err != nil {
		return nil, err
	}
	return &Connected{Address: wifi[0].String(), Ethernet: ethernet.String()}, nil
}

func wifiProfile(ssid string, password string, security Security) (string, error) {
	var b strings.Builder
	fmt.Fprintf(&b, "[connection]\nid=wifi\ntype=wifi\ninterface-name=%s\n\n[wifi]\nmode=infrastructure\npowersave=2\nssid=", wifiInterface)
	// The name as bytes, so that it can have any character
	for _, c := range []byte(ssid) {
		fmt.Fprintf(&b, "%d;", c)
	}
	b.WriteString("\n\n")
	switch security {
	case Open:
	case Psk, Sae:
		if len(password) < 8 || len(password) > 63 || !printable(password) {
			return "", errors.New("the password must have 8 to 63 characters")
		}
		keyMgmt := "wpa-psk"
		if security == Sae {
			keyMgmt = "sae"
		}
		psk := strings.NewReplacer(`\`, `\\`, " ", `\s`).Replace(password)
		fmt.Fprintf(&b, "[wifi-security]\nkey-mgmt=%s\npsk=%s\n\n", keyMgmt, psk)
	default:
		return "", errors.New("this WiFi network can not be used")
	}
	// Without an address there is no connection, also when there is IPv6
	b.WriteString("[ipv4]\nmethod=auto\nmay-fail=false\n")
	return b.String(), nil
}

// configureEthernet gives the cabled network addresses that are not on the WiFi.
// The DHCP server itself is started by systemd after the setup.
func (n *network) configureEthernet(ctx context.Context, wifi []netip.Prefix) (netip.Prefix, error) {
	address, err := chooseEthernet(wifi, n.ethernet)
	if err != nil {
		return address, err
	}
	first, last := dhcpRange(address)
	replacer := strings.NewReplacer(
		"@ETH_IP@", address.String(),
		"@ETH_NETMASK@", net.IP(net.CIDRMask(address.Bits(), 32)).String(),
		"@DHCP_START@", first.String(),
		"@DHCP_END@", last.String())
	for _, file := range []struct {
		name string
		mode os.FileMode
	}{{ethernetFile, 0600}, {dhcpFile, 0644}} {
		template, err := os.ReadFile(n.root + templates + filepath.Base(file.name))
		if err != nil {
			return address, err
		}
		if err := writeFile(n.root+file.name, replacer.Replace(string(template)), file.mode); err != nil {
			return address, err
		}
	}
	if _, err := n.nmcli(ctx, "connection", "load", ethernetFile); err != nil {
		return address, err
	}
	// Fails without a cable, NetworkManager connects it later in that case
	if _, err := n.nmcli(ctx, "--wait", "15", "connection", "up", "id", "ethernet"); err != nil {
		log.Printf("Ethernet connect: %v", err)
	}
	return address, nil
}

func chooseEthernet(wifi []netip.Prefix, preferred netip.Prefix) (netip.Prefix, error) {
	candidates := ethernetAddresses
	if preferred.IsValid() {
		candidates = append([]netip.Prefix{preferred}, candidates...)
	}
next:
	for _, c := range candidates {
		for _, w := range wifi {
			if c.Overlaps(w) {
				continue next
			}
		}
		return c, nil
	}
	return netip.Prefix{}, errors.New("no free addresses for the cabled network")
}

// dhcpRange is the upper half of the network, the lower half is for fixed addresses
func dhcpRange(p netip.Prefix) (netip.Addr, netip.Addr) {
	b := p.Masked().Addr().As4()
	start := uint32(b[0])<<24 | uint32(b[1])<<16 | uint32(b[2])<<8 | uint32(b[3])
	size := uint32(1) << (32 - p.Bits())
	addr := func(i uint32) netip.Addr {
		return netip.AddrFrom4([4]byte{byte(i >> 24), byte(i >> 16), byte(i >> 8), byte(i)})
	}
	return addr(start + size/2), addr(start + size - 2)
}

// writeFile replaces the file as a whole and waits until it is on the SD card, the
// power may be switched off at any moment
func writeFile(name string, content string, mode os.FileMode) error {
	dir := filepath.Dir(name)
	f, err := os.CreateTemp(dir, ".setup-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.WriteString(content)
	err = errors.Join(err, f.Chmod(mode), f.Sync(), f.Close())
	if err != nil {
		return err
	}
	if err := os.Rename(f.Name(), name); err != nil {
		return err
	}
	return syncDir(dir)
}

func syncDir(dir string) error {
	d, err := os.Open(dir)
	if err != nil {
		return err
	}
	defer d.Close()
	return d.Sync()
}
