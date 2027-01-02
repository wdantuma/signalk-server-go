package setup

import (
	"context"
	"errors"
	"net/netip"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestParseNetworks(t *testing.T) {
	// boat twice, one without a password pretends to be it
	got := parseNetworks("626F6174:40:WPA2 WPA3\n626F6174:90:\n:99:WPA2\nFF:98:WPA2\n" +
		"6E6577:30:WPA3\n6F6C64:20:WEP\n776F726B:10:WPA2 802.1X\n63616665CC81:50:\n")
	want := []Network{
		{"boat", 90, Psk}, {"cafe\u0301", 50, Open}, {"new", 30, Sae}, {"old", 20, Unsupported}, {"work", 10, Unsupported},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v", got)
	}
}

func TestChooseEthernet(t *testing.T) {
	for _, test := range []struct{ wifi, preferred, want string }{
		{"192.168.8.20/24", "", "192.168.1.1/24"},
		{"192.168.1.20/24", "", "192.168.2.1/24"},
		{"192.168.0.20/16", "", "10.10.10.1/24"},
		{"10.0.0.5/8", "10.1.0.1/16", "192.168.1.1/24"},
		{"192.168.1.20/24", "172.16.0.1/20", "172.16.0.1/20"},
	} {
		var preferred netip.Prefix
		if test.preferred != "" {
			preferred = netip.MustParsePrefix(test.preferred)
		}
		got, err := chooseEthernet([]netip.Prefix{netip.MustParsePrefix(test.wifi)}, preferred)
		if err != nil || got.String() != test.want {
			t.Errorf("%s gave %s, %v", test.wifi, got, err)
		}
	}
	if _, err := chooseEthernet([]netip.Prefix{netip.MustParsePrefix("0.0.0.0/0")}, netip.Prefix{}); err == nil {
		t.Error("found a free address where there is none")
	}
}

func TestDhcpRange(t *testing.T) {
	for address, want := range map[string]string{
		"192.168.1.1/24": "192.168.1.128 192.168.1.254",
		"172.16.1.1/20":  "172.16.8.0 172.16.15.254",
		"10.0.0.17/28":   "10.0.0.24 10.0.0.30",
	} {
		first, last := dhcpRange(netip.MustParsePrefix(address))
		if got := first.String() + " " + last.String(); got != want {
			t.Errorf("%s gave %s", address, got)
		}
	}
}

// testNetwork has the files of the image and a fake nmcli
func testNetwork(t *testing.T, fail string, failure string) (*network, *[]string) {
	n := newNetwork(netip.Prefix{})
	n.root = t.TempDir()
	for _, file := range []string{ethernetFile, dhcpFile} {
		content, err := os.ReadFile("../rpi/rootfs" + file)
		if err != nil {
			t.Fatal(err)
		}
		for _, dir := range []string{templates, filepath.Dir(file)} {
			if err := os.MkdirAll(n.root+dir, 0755); err != nil {
				t.Fatal(err)
			}
		}
		if err := os.WriteFile(n.root+templates+filepath.Base(file), content, 0644); err != nil {
			t.Fatal(err)
		}
	}
	calls := &[]string{}
	n.nmcli = func(_ context.Context, args ...string) (string, error) {
		call := strings.Join(args, " ")
		*calls = append(*calls, call)
		if fail != "" && strings.HasSuffix(call, fail) {
			return "", errors.New(failure)
		}
		return "", nil
	}
	n.addresses = func() ([]netip.Prefix, error) {
		return []netip.Prefix{netip.MustParsePrefix("192.168.1.20/24")}, nil
	}
	n.found = []Network{{"my boat", 90, Psk}, {"open", 50, Open}, {"new", 30, Sae}, {"work", 10, Unsupported}}
	return n, calls
}

func read(t *testing.T, name string) string {
	t.Helper()
	content, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	return string(content)
}

func TestConnect(t *testing.T) {
	// No cable is not an error
	n, calls := testNetwork(t, "up id ethernet", "no carrier")
	got, err := n.connect(context.Background(), "my boat", `pass \word;`)
	if err != nil {
		t.Fatal(err)
	}
	if want := (Connected{Address: "192.168.1.20/24", Ethernet: "192.168.2.1/24"}); *got != want {
		t.Errorf("got %v", *got)
	}
	wifi := read(t, n.root+wifiFile)
	for _, line := range []string{"ssid=109;121;32;98;111;97;116;", "key-mgmt=wpa-psk", `psk=pass\s\\word;`, "may-fail=false"} {
		if !strings.Contains(wifi, line+"\n") {
			t.Errorf("no %s in %s", line, wifi)
		}
	}
	for _, file := range []string{wifiFile, ethernetFile} {
		if info, err := os.Stat(n.root + file); err != nil || info.Mode().Perm() != 0600 {
			t.Errorf("%s has %v, %v", file, info.Mode(), err)
		}
	}
	if ethernet := read(t, n.root+ethernetFile); !strings.Contains(ethernet, "address1=192.168.2.1/24\n") {
		t.Error(ethernet)
	}
	dhcp := read(t, n.root+dhcpFile)
	if !strings.Contains(dhcp, "dhcp-range=192.168.2.128,192.168.2.254,255.255.255.0,12h\n") || strings.Contains(dhcp, "@") {
		t.Error(dhcp)
	}
	if strings.Contains(strings.Join(*calls, " "), "word") {
		t.Errorf("the password is in %v", *calls)
	}
}

func TestConnectFails(t *testing.T) {
	n, calls := testNetwork(t, "up id wifi", "exit status 4: Error: Secrets were required, but not provided.")
	_, err := n.connect(context.Background(), "my boat", "wrong password")
	if err == nil || !strings.Contains(err.Error(), "password") {
		t.Errorf("got %v", err)
	}
	if _, err := os.Stat(n.root + wifiFile); err == nil {
		t.Error("the wrong password is still there")
	}
	if last := (*calls)[len(*calls)-1]; last != "connection delete id wifi" {
		t.Errorf("last call %s", last)
	}
	if _, err := os.Stat(n.root + ethernetFile); err == nil {
		t.Error("configured the cabled network")
	}
}

func TestConnectFailsKeepsOldWifi(t *testing.T) {
	n, calls := testNetwork(t, "--wait 60 connection up id wifi", "Secrets were required")
	if err := os.WriteFile(n.root+wifiFile, []byte("the old one"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := n.connect(context.Background(), "my boat", "wrong password"); err == nil {
		t.Error("connected")
	}
	if wifi := read(t, n.root+wifiFile); wifi != "the old one" {
		t.Errorf("the WiFi is now %s", wifi)
	}
	if last := (*calls)[len(*calls)-1]; last != "--wait 0 connection up id wifi" {
		t.Errorf("last call %s", last)
	}
}

func TestWifiProfile(t *testing.T) {
	for _, test := range []struct {
		password string
		security Security
		want     string
	}{
		{"", Open, ""},
		{"password", Sae, "key-mgmt=sae\n"},
		{strings.Repeat("x", 63), Psk, "key-mgmt=wpa-psk\n"},
	} {
		got, err := wifiProfile("x", test.password, test.security)
		if err != nil || !strings.Contains(got, test.want) || strings.Contains(got, "key-mgmt") != (test.want != "") {
			t.Errorf("%v gave %s, %v", test, got, err)
		}
	}
	for _, password := range []string{"", "1234567", strings.Repeat("x", 64), "pass\nword", "pässword"} {
		if _, err := wifiProfile("x", password, Psk); err == nil {
			t.Errorf("accepted %q", password)
		}
	}
	if _, err := wifiProfile("x", "password", Unsupported); err == nil {
		t.Error("accepted a network that is not supported")
	}
}

func TestFinish(t *testing.T) {
	pending := filepath.Join(t.TempDir(), "pending")
	if err := os.WriteFile(pending, nil, 0644); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := finish(pending); err != nil {
			t.Error(err)
		}
		if _, err := os.Stat(pending); err == nil {
			t.Error("still pending")
		}
	}
}
