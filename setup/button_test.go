package setup

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"
)

func TestWaitHeld(t *testing.T) {
	for _, test := range []struct {
		levels string // the last one stays
		held   bool
	}{
		{"0001", true},
		{"01111011110", false}, // not long enough
		{"1", false},           // never released
		{"1101", true},
		{"0", false},
	} {
		ctx, cancel := context.WithTimeout(context.Background(), 400*time.Millisecond)
		i := -1
		err := waitHeld(ctx, func() (bool, error) {
			i = min(i+1, len(test.levels)-1)
			return test.levels[i] == '1', nil
		}, 10*time.Millisecond, 100*time.Millisecond)
		cancel()
		if (err == nil) != test.held {
			t.Errorf("%s gave %v", test.levels, err)
		}
	}
	broken := errors.New("broken")
	if err := waitHeld(context.Background(), func() (bool, error) { return false, broken }, time.Millisecond, 0); err != broken {
		t.Errorf("got %v", err)
	}
}

func TestLight(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(dir+"/trigger", []byte("none timer [mmc0] default-on\n"), 0644); err != nil {
		t.Fatal(err)
	}
	// The values of the light during one and a half second
	watch := func() string {
		var seen strings.Builder
		for range 75 {
			if b, _ := os.ReadFile(dir + "/brightness"); len(b) == 1 && !strings.HasSuffix(seen.String(), string(b)) {
				seen.Write(b)
			}
			time.Sleep(20 * time.Millisecond)
		}
		return seen.String()
	}
	l := startLight(dir)
	if seen := watch(); seen != "1" || read(t, dir+"/trigger") != "none" {
		t.Errorf("not on, %s", seen)
	}
	l.blink(true)
	if seen := watch(); strings.Count(seen, "0") < 2 {
		t.Errorf("does not blink, %s", seen)
	}
	l.blink(false)
	time.Sleep(2 * blinkTime)
	if seen := watch(); seen != "1" {
		t.Errorf("still blinks, %s", seen)
	}
	l.stop()
	if trigger := read(t, dir+"/trigger"); trigger != "mmc0" {
		t.Errorf("trigger %s", trigger)
	}
	l = startLight(dir + "/missing")
	l.blink(true)
	l.stop()
}
