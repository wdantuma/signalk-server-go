package setup

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"os"
	"os/exec"
	"regexp"
	"strings"
)

const (
	hostnameFile = "/etc/hostname"
	hostsFile    = "/etc/hosts"
	serverFile   = "/etc/default/signalk-server-go" // environment of the server

	loginUser = "pi"
)

var (
	validHostname = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$`)
	validMmsi     = regexp.MustCompile(`^([0-9]{9})?$`)
	hostsLine     = regexp.MustCompile(`(?m)^127\.0\.1\.1\s.*$`)
	mmsiLine      = regexp.MustCompile(`(?m)^MMSI=(.*)$`)
)

// Settings are what makes one Raspberry Pi different from another one with the
// same image
type Settings struct {
	Hostname string `json:"hostname"`
	Mmsi     string `json:"mmsi"` // may be empty
	// LoginPassword is for ssh and the console. Empty leaves it as it is, on an
	// image without one that means that there is no login with a password.
	LoginPassword string `json:"loginPassword,omitempty"`
}

func (s Settings) validate() error {
	if !validHostname.MatchString(s.Hostname) {
		return errors.New("the name may only have a-z, 0-9 and -")
	}
	if !validMmsi.MatchString(s.Mmsi) {
		return errors.New("the MMSI must have 9 digits")
	}
	if p := s.LoginPassword; p != "" && (len(p) < 8 || len(p) > 128 || !printable(p)) {
		return errors.New("the login password must have at least 8 characters, without accents")
	}
	return nil
}

func printable(s string) bool {
	return !strings.ContainsFunc(s, func(r rune) bool { return r < ' ' || r > '~' })
}

// system changes the settings of the Raspberry Pi itself
type system struct {
	root string // of the file system, for the tests
	run  func(ctx context.Context, stdin string, name string, args ...string) error
}

func runCommand(ctx context.Context, stdin string, name string, args ...string) error {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Stdin = strings.NewReader(stdin)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("%s: %w: %s", name, err, strings.TrimSpace(string(out)))
	}
	return nil
}

// current returns the settings that are on the image
func (s *system) current() (Settings, error) {
	hostname, err := os.ReadFile(s.root + hostnameFile)
	if err != nil {
		return Settings{}, err
	}
	server, err := os.ReadFile(s.root + serverFile)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return Settings{}, err
	}
	result := Settings{Hostname: strings.TrimSpace(string(hostname))}
	if m := mmsiLine.FindSubmatch(server); m != nil {
		result.Mmsi = string(m[1])
	}
	return result, nil
}

// setHostname is done before the WiFi is connected, which tells the name to the router
func (s *system) setHostname(ctx context.Context, hostname string) error {
	if err := s.run(ctx, "", "hostnamectl", "set-hostname", hostname); err != nil {
		return err
	}
	if err := writeFile(s.root+hostnameFile, hostname+"\n", 0644); err != nil {
		return err
	}
	if err := replaceLine(s.root+hostsFile, hostsLine, "127.0.1.1\t"+hostname); err != nil {
		return err
	}
	// It makes the .local name, and has read the old one
	if err := s.run(ctx, "", "systemctl", "try-restart", "avahi-daemon.service"); err != nil {
		log.Println(err)
	}
	return nil
}

// apply does the rest, when the WiFi is connected
func (s *system) apply(ctx context.Context, settings Settings) error {
	if err := replaceLine(s.root+serverFile, mmsiLine, "MMSI="+settings.Mmsi); err != nil {
		return err
	}
	if settings.LoginPassword == "" {
		return nil
	}
	if err := s.run(ctx, loginUser+":"+settings.LoginPassword+"\n", "chpasswd"); err != nil {
		log.Println(err)
		return errors.New("could not set the login password")
	}
	return nil
}

// replaceLine replaces the line that matches, or adds it. line has no $ in it
func replaceLine(name string, match *regexp.Regexp, line string) error {
	content, err := os.ReadFile(name)
	if err != nil {
		return err
	}
	text := string(content)
	if match.MatchString(text) {
		text = match.ReplaceAllString(text, line)
	} else {
		if text != "" && !strings.HasSuffix(text, "\n") {
			text += "\n"
		}
		text += line + "\n"
	}
	return writeFile(name, text, 0644)
}
