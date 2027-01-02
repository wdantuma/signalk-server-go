package setup

import (
	"context"
	"errors"
	"os"
	"reflect"
	"strings"
	"testing"
)

func testSystem(t *testing.T) (*system, *[]string) {
	s := &system{root: t.TempDir()}
	if err := os.MkdirAll(s.root+"/etc/default", 0755); err != nil {
		t.Fatal(err)
	}
	server, err := os.ReadFile("../rpi/rootfs" + serverFile)
	if err != nil {
		t.Fatal(err)
	}
	for name, content := range map[string]string{
		hostnameFile: "signalk\n",
		hostsFile:    "127.0.0.1\tlocalhost\n\n127.0.1.1\t\tsignalk\n",
		serverFile:   strings.ReplaceAll(string(server), "MMSI=\n", "MMSI=111111111\n"),
	} {
		if err := os.WriteFile(s.root+name, []byte(content), 0644); err != nil {
			t.Fatal(err)
		}
	}
	calls := &[]string{}
	s.run = func(_ context.Context, stdin string, name string, args ...string) error {
		*calls = append(*calls, strings.Join(append([]string{name}, args...), " ")+"|"+stdin)
		return nil
	}
	return s, calls
}

func TestSystem(t *testing.T) {
	s, calls := testSystem(t)
	if got, err := s.current(); err != nil || got != (Settings{Hostname: "signalk", Mmsi: "111111111"}) {
		t.Errorf("got %v, %v", got, err)
	}
	ctx := context.Background()
	want := Settings{Hostname: "myboat", Mmsi: "244810236"}
	if err := errors.Join(s.setHostname(ctx, want.Hostname), s.apply(ctx, want)); err != nil {
		t.Fatal(err)
	}
	if got, err := s.current(); err != nil || got != want {
		t.Errorf("got %v, %v", got, err)
	}
	if hosts := read(t, s.root+hostsFile); hosts != "127.0.0.1\tlocalhost\n\n127.0.1.1\tmyboat\n" {
		t.Errorf("hosts %q", hosts)
	}
	if server := read(t, s.root+serverFile); !strings.Contains(server, "SIGNALK_ARGS=") || strings.Count(server, "MMSI=") != 1 {
		t.Error(server)
	}
	want.Mmsi, want.LoginPassword = "", "pass: word"
	if err := s.apply(ctx, want); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.current(); got.Mmsi != "" {
		t.Errorf("MMSI still %s", got.Mmsi)
	}
	if want := []string{"hostnamectl set-hostname myboat|", "systemctl try-restart avahi-daemon.service|", "chpasswd|pi:pass: word\n"}; !reflect.DeepEqual(*calls, want) {
		t.Errorf("calls %q", *calls)
	}
}

func TestValidate(t *testing.T) {
	for _, s := range []Settings{{Hostname: "a"}, {"my-boat", "244810236", "12345678"}} {
		if err := s.validate(); err != nil {
			t.Errorf("%v: %v", s, err)
		}
	}
	for _, s := range []Settings{
		{}, {Hostname: "MyBoat"}, {Hostname: "-a"}, {Hostname: "a.local"}, {Hostname: "a\n"}, {Hostname: strings.Repeat("a", 64)},
		{Hostname: "a", Mmsi: "12345678"}, {Hostname: "a", Mmsi: "123456789\n"},
		{Hostname: "a", LoginPassword: "short"}, {Hostname: "a", LoginPassword: "password\nroot:password"},
	} {
		if s.validate() == nil {
			t.Errorf("accepted %q", s)
		}
	}
}
