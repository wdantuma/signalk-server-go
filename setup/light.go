package setup

import (
	"log"
	"os"
	"regexp"
	"sync/atomic"
	"time"
)

const (
	activityLight = "/sys/class/leds/ACT" // the green one

	blinkTime  = 250 * time.Millisecond
	blinkLimit = 2 * time.Minute
)

var currentTrigger = regexp.MustCompile(`\[(.+?)\]`)

// light shows the user which Raspberry Pi this is. It is on during the setup and
// blinks when the app is connected.
type light struct {
	dir        string
	trigger    string       // what it showed before
	blinkUntil atomic.Int64 // unix time in milliseconds
	stopped    chan struct{}
	ended      chan struct{}
}

func startLight(dir string) *light {
	l := &light{dir: dir, stopped: make(chan struct{}), ended: make(chan struct{})}
	triggers, err := os.ReadFile(dir + "/trigger")
	if err == nil {
		err = l.write("trigger", "none")
	}
	if err != nil {
		log.Printf("No light: %v", err)
		close(l.ended)
		return l
	}
	if m := currentTrigger.FindSubmatch(triggers); m != nil {
		l.trigger = string(m[1])
	}
	go l.run()
	return l
}

func (l *light) write(name string, value string) error {
	return os.WriteFile(l.dir+"/"+name, []byte(value), 0644)
}

func (l *light) run() {
	defer close(l.ended)
	ticker := time.NewTicker(blinkTime)
	defer ticker.Stop()
	for on := true; ; on = !on || time.Now().UnixMilli() > l.blinkUntil.Load() {
		value := "0"
		if on {
			value = "1"
		}
		if err := l.write("brightness", value); err != nil {
			log.Printf("Light: %v", err)
		}
		select {
		case <-l.stopped:
			if err := l.write("trigger", l.trigger); err != nil {
				log.Printf("Light: %v", err)
			}
			return
		case <-ticker.C:
		}
	}
}

func (l *light) blink(on bool) {
	var until int64
	if on {
		until = time.Now().Add(blinkLimit).UnixMilli()
	}
	l.blinkUntil.Store(until)
}

// stop gives the light back its normal use
func (l *light) stop() {
	close(l.stopped)
	<-l.ended
}
