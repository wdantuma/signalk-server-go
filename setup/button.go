package setup

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"log"
	"os"
	"syscall"
	"time"
	"unsafe"
)

const (
	gpioChip = "/dev/gpiochip0"

	holdTime = 3 * time.Second
	pollTime = 100 * time.Millisecond
)

// The services that use what the setup changes
var services = []string{"dhcp-ethernet.service", "mayara-server.service", "signalk-server-go.service"}

// RunButton waits until the button between the GPIO and ground is held, and then
// does the setup. It returns after that, also when nobody used the app.
func RunButton(ctx context.Context, gpio int, options Options) error {
	button, err := openButton(gpioChip, gpio)
	if err != nil {
		return err
	}
	err = waitHeld(ctx, button.pressed, pollTime, holdTime)
	button.close()
	if err != nil {
		return err
	}
	log.Println("The button for the setup is pressed")
	if err := Run(ctx, options); errors.Is(err, ErrExpired) {
		log.Println(err)
		return nil
	} else if err != nil {
		return err
	}
	return runCommand(ctx, "", "systemctl", append([]string{"--no-block", "restart"}, services...)...)
}

// waitHeld returns when the button is held long enough. It has to be seen
// released first, so that something else that keeps the GPIO low is not a button.
func waitHeld(ctx context.Context, pressed func() (bool, error), poll time.Duration, hold time.Duration) error {
	ticker := time.NewTicker(poll)
	defer ticker.Stop()
	released := false
	var since time.Time
	for {
		down, err := pressed()
		switch {
		case err != nil:
			return err
		case !down:
			released, since = true, time.Time{}
		case released && since.IsZero():
			since = time.Now()
		case released && time.Since(since) >= hold:
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
		}
	}
}

// The GPIO character device, see linux/gpio.h
const (
	gpioGetLine   = 0xc250b407 // GPIO_V2_GET_LINE_IOCTL
	gpioGetValues = 0xc010b40e // GPIO_V2_LINE_GET_VALUES_IOCTL

	gpioActiveLow = 1 << 1
	gpioInput     = 1 << 2
	gpioPullUp    = 1 << 8
)

type button struct{ line int }

func openButton(chip string, gpio int) (*button, error) {
	f, err := os.Open(chip)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	// struct gpio_v2_line_request, with one line
	var request [592]byte
	binary.NativeEndian.PutUint32(request[0:], uint32(gpio))
	copy(request[256:], "signalk-setup")
	binary.NativeEndian.PutUint64(request[288:], gpioInput|gpioActiveLow|gpioPullUp)
	binary.NativeEndian.PutUint32(request[560:], 1)
	if err := ioctl(f.Fd(), gpioGetLine, unsafe.Pointer(&request)); err != nil {
		return nil, fmt.Errorf("GPIO %d: %w", gpio, err)
	}
	return &button{line: int(int32(binary.NativeEndian.Uint32(request[588:])))}, nil
}

func (b *button) pressed() (bool, error) {
	// struct gpio_v2_line_values, bits and mask
	values := [2]uint64{0, 1}
	if err := ioctl(uintptr(b.line), gpioGetValues, unsafe.Pointer(&values)); err != nil {
		return false, err
	}
	return values[0]&1 != 0, nil
}

func (b *button) close() { syscall.Close(b.line) }

func ioctl(fd uintptr, request uintptr, arg unsafe.Pointer) error {
	if _, _, errno := syscall.Syscall(syscall.SYS_IOCTL, fd, request, uintptr(arg)); errno != 0 {
		return errno
	}
	return nil
}
