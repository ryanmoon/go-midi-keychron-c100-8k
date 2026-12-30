// PURPOSE: Tests for the HID transport's read loop: skipping other clients' reports and report-size handling.
// PURPOSE: Fakes only the byte-level report queue; the framing logic under test is the real code.
package via

import (
	"context"
	"errors"
	"strings"
	"testing"
)

// queuedIO hands back a scripted sequence of input reports and records what was written.
type queuedIO struct {
	reports [][]byte
	readErr error
	written [][]byte
}

func (q *queuedIO) Write(_ context.Context, b []byte) (int, error) {
	q.written = append(q.written, append([]byte(nil), b...))
	return len(b), nil
}

func (q *queuedIO) Read(_ context.Context, b []byte) (int, error) {
	if q.readErr != nil {
		return 0, q.readErr
	}
	if len(q.reports) == 0 {
		return 0, errors.New("no more scripted reports")
	}
	r := q.reports[0]
	q.reports = q.reports[1:]
	return copy(b, r), nil
}

func (q *queuedIO) Close() error { return nil }

func report(cmd byte, rest ...byte) []byte {
	r := make([]byte, ReportSize)
	r[0] = cmd
	copy(r[1:], rest)
	return r
}

func TestExchangeFramesRequestBehindZeroReportID(t *testing.T) {
	q := &queuedIO{reports: [][]byte{report(cmdProtocolVersion, 0, 12)}}
	tr := &hidTransport{dev: q}
	reply, err := tr.Exchange(t.Context(), Request{cmdProtocolVersion})
	if err != nil {
		t.Fatal(err)
	}
	if reply[1] != 0 || reply[2] != 12 {
		t.Errorf("reply payload = % x, want 00 0c", reply[1:3])
	}
	if len(q.written) != 1 || len(q.written[0]) != 1+ReportSize || q.written[0][0] != 0 || q.written[0][1] != cmdProtocolVersion {
		t.Errorf("wrote % x, want a zero report ID followed by the 32-byte request", q.written)
	}
}

func TestExchangeSkipsReportsForOtherCommands(t *testing.T) {
	q := &queuedIO{reports: [][]byte{
		report(0xA2, 0x01), // Keychron's own protocol, meant for another client
		report(cmdGetBuffer, 0, 0, 4),
		report(cmdLayerCount, 4),
	}}
	reply, err := (&hidTransport{dev: q}).Exchange(t.Context(), Request{cmdLayerCount})
	if err != nil {
		t.Fatal(err)
	}
	if reply[0] != cmdLayerCount || reply[1] != 4 {
		t.Errorf("reply = % x, want the layer-count reply", reply[:2])
	}
}

func TestExchangeSkipsAnotherClientsReplyToTheSameCommand(t *testing.T) {
	q := &queuedIO{reports: [][]byte{
		report(cmdGetBuffer, 0, 56, 28, 0xAA), // answers someone else's offset
		report(cmdGetBuffer, 0, 0, 28, 0xBB),
	}}
	reply, err := (&hidTransport{dev: q}).Exchange(t.Context(), Request{cmdGetBuffer, 0, 0, 28})
	if err != nil {
		t.Fatal(err)
	}
	if reply[4] != 0xBB {
		t.Errorf("reply data begins %#02x, want the reply echoing our offset (0xbb)", reply[4])
	}
}

func TestExchangeReturnsUnhandledMarker(t *testing.T) {
	q := &queuedIO{reports: [][]byte{report(cmdUnhandled)}}
	reply, err := (&hidTransport{dev: q}).Exchange(t.Context(), Request{cmdLayerCount})
	if err != nil || reply[0] != cmdUnhandled {
		t.Fatalf("reply[0] = %#02x, err = %v; want the 0xff marker passed through", reply[0], err)
	}
}

func TestExchangeGivesUpOnEndlessStrays(t *testing.T) {
	q := &queuedIO{}
	for range maxStrayReports + 5 {
		q.reports = append(q.reports, report(0xA2))
	}
	_, err := (&hidTransport{dev: q}).Exchange(t.Context(), Request{cmdLayerCount})
	if err == nil || !strings.Contains(err.Error(), "no reply") {
		t.Fatalf("err = %v, want a no-reply error naming the skipped traffic", err)
	}
	if !strings.Contains(err.Error(), "a2") {
		t.Errorf("err = %v, want the stray report's leading bytes in the message", err)
	}
}

func TestExchangeStripsLeadingReportID(t *testing.T) {
	// Some platforms deliver 33 bytes: a zero report ID, then the report.
	q := &queuedIO{reports: [][]byte{append([]byte{0}, report(cmdLayerCount, 4)...)}}
	reply, err := (&hidTransport{dev: q}).Exchange(t.Context(), Request{cmdLayerCount})
	if err != nil || reply[0] != cmdLayerCount || reply[1] != 4 {
		t.Fatalf("reply = % x, err = %v; want the report with its ID byte removed", reply[:2], err)
	}
}

func TestExchangeRejectsShortReports(t *testing.T) {
	q := &queuedIO{reports: [][]byte{make([]byte, 5)}}
	if _, err := (&hidTransport{dev: q}).Exchange(t.Context(), Request{cmdLayerCount}); err == nil {
		t.Fatal("a 5-byte report returned no error")
	}
}

func TestExchangeSurfacesReadErrors(t *testing.T) {
	q := &queuedIO{readErr: context.DeadlineExceeded}
	_, err := (&hidTransport{dev: q}).Exchange(t.Context(), Request{cmdLayerCount})
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("err = %v, want it to wrap context.DeadlineExceeded", err)
	}
}
