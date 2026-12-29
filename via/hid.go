// PURPOSE: HID transport for via: finds the C100 8K's raw HID interface and exchanges 32-byte reports.
// PURPOSE: Pure Go (IOKit through purego on macOS), so the whole tool builds with CGO_ENABLED=0.
package via

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/telesma-app/hid" // pure-Go HID I/O; IOKit via purego on macOS
)

// Open connects to the one C100 8K on the system. It fails when none or several are attached;
// with several, pick one by path using OpenPath.
func Open() (*Device, error) {
	paths, err := Paths()
	if err != nil {
		return nil, err
	}
	switch len(paths) {
	case 0:
		return nil, fmt.Errorf("via: no C100 8K found (VID:PID %04x:%04x, usage page %#04x): "+
			"check it is plugged in over USB and not in bootloader mode", VendorID, ProductID, UsagePage)
	case 1:
		return OpenPath(paths[0])
	default:
		return nil, fmt.Errorf("via: found %d C100 8K pads, pass one path explicitly: %s", len(paths), strings.Join(paths, ", "))
	}
}

// OpenPath connects to the pad at a HID device path, as listed by Paths.
func OpenPath(path string) (*Device, error) {
	dev, err := hid.OpenPath(path)
	if err != nil {
		return nil, fmt.Errorf("via: open %s: %w", path, err)
	}
	return NewDevice(&hidTransport{dev: dev}), nil
}

// Paths lists the HID paths of every attached C100 8K.
func Paths() ([]string, error) {
	var paths []string
	for info, err := range hid.Enumerate(
		hid.WithVendorID(VendorID),
		hid.WithProductID(ProductID),
		hid.WithUsagePage(UsagePage),
		hid.WithUsage(Usage),
	) {
		if err != nil {
			return nil, fmt.Errorf("via: enumerate HID devices: %w", err)
		}
		paths = append(paths, info.Path)
	}
	return paths, nil
}

type hidTransport struct {
	dev *hid.Device
}

// Exchange writes the request behind a zero report ID (the VIA interface has no numbered reports)
// and reads one report back.
func (h *hidTransport) Exchange(ctx context.Context, req Request) (Reply, error) {
	var reply Reply
	out := make([]byte, 1+ReportSize)
	copy(out[1:], req[:])
	if _, err := h.dev.Write(ctx, out); err != nil {
		return reply, fmt.Errorf("write report: %w", err)
	}

	// Some platforms prepend the zero report ID to what they read, so leave room for it.
	in := make([]byte, 1+ReportSize)
	n, err := h.dev.Read(ctx, in)
	if err != nil {
		return reply, fmt.Errorf("read reply: %w", err)
	}
	switch n {
	case ReportSize:
		copy(reply[:], in[:ReportSize])
	case 1 + ReportSize:
		copy(reply[:], in[1:])
	default:
		return reply, fmt.Errorf("read reply: got %d bytes, want %d", n, ReportSize)
	}
	return reply, nil
}

func (h *hidTransport) Close() error {
	if err := h.dev.Close(); err != nil {
		return errors.Join(errors.New("via: close HID device"), err)
	}
	return nil
}
