package main

import (
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/softovick/dwin-go/dwin"
	"github.com/softovick/dwin-go/dwin/adv"
	"github.com/softovick/dwin-go/dwin/serial"
)

// flashEvent is one progress tick; final marks the end of the upload.
type flashEvent struct {
	done, total int
	final       bool
	err         error
	kept        []int
}

// liveInfo is the panel state shown in the live panel.
type liveInfo struct {
	port          string
	ctp, gui, os  int
	width, height int
	page          uint16
	flash         uint16
}

func (i liveInfo) header() string {
	version := fmt.Sprintf("CTP %02X GUI %02X OS %02X", i.ctp, i.gui, i.os)
	return fmt.Sprintf("%s · %dx%d · page %d · 0x00AA %#04X",
		version, i.width, i.height, i.page, i.flash)
}

type liveSession struct {
	mu      sync.Mutex
	d       *dwin.Display
	id      int
	port    string
	pageICL map[int]int
	closed  bool
}

func (s *liveSession) close() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return
	}
	s.closed = true
	s.d.Close()
}

type liveConnectedMsg struct {
	id      int
	session *liveSession
	info    liveInfo
	err     error
}

type livePollMsg struct {
	id     int
	events []string
	page   uint16
	flash  uint16
	err    error
}

type liveTickMsg struct{ id int }

type liveActionMsg struct {
	id   int
	text string
	err  error
}

type liveStatusMsg struct {
	id   int
	info liveInfo
	err  error
}

func serialCandidates() []string {
	ports := serial.Candidates()
	if len(ports) > 6 {
		ports = ports[:6]
	}
	return ports
}

func isFakePort(port string) bool {
	switch strings.ToLower(strings.TrimSpace(port)) {
	case "fake", "emu", "emulator":
		return true
	}
	return false
}

// newFakePanel seeds the in-memory panel with the identity values the live view reads.
func newFakePanel(width, height int) *dwin.FakeDisplay {
	f := dwin.NewFakeDisplay(0x10000)
	d := dwin.New(f)
	_ = d.WriteVP(dwin.VPCTPVersion, []uint16{0x0046, 0x6522})
	_ = d.WriteVP(dwin.VPLcdHor, []uint16{uint16(width), uint16(height)})
	_ = d.WriteVP(dwin.VPPageNow, []uint16{0})
	return f
}

func liveConnectCmd(port string, id int, pageICL map[int]int, width, height int) tea.Cmd {
	return func() tea.Msg {
		var t dwin.Transport
		if isFakePort(port) {
			t = newFakePanel(width, height)
		} else {
			var err error
			t, err = serial.Open(port, 115200)
			if err != nil {
				return liveConnectedMsg{id: id, err: err}
			}
		}
		d := dwin.New(t)
		d.Timeout = 600 * time.Millisecond
		d.Retries = 1
		session := &liveSession{d: d, id: id, port: port, pageICL: pageICL}
		info, err := readLiveInfo(d, port)
		if err != nil {
			d.Close()
			return liveConnectedMsg{id: id, err: err}
		}
		return liveConnectedMsg{id: id, session: session, info: info}
	}
}

func readLiveInfo(d *dwin.Display, port string) (liveInfo, error) {
	info := liveInfo{port: port}
	version, err := d.Version()
	if err != nil {
		return info, fmt.Errorf("version: %w", err)
	}
	info.ctp, info.gui, info.os = int(version.CTP), int(version.GUI), int(version.OS)
	width, height, err := d.Resolution()
	if err != nil {
		return info, fmt.Errorf("resolution: %w", err)
	}
	info.width, info.height = int(width), int(height)
	page, err := d.Page()
	if err != nil {
		return info, fmt.Errorf("page: %w", err)
	}
	info.page = page
	flash, err := d.ReadVP(dwin.VPExternalFl, 1)
	if err != nil {
		return info, fmt.Errorf("VP 0x00AA: %w", err)
	}
	info.flash = flash[0]
	return info, nil
}

func liveTickCmd(id int) tea.Cmd {
	return tea.Tick(400*time.Millisecond, func(time.Time) tea.Msg {
		return liveTickMsg{id: id}
	})
}

func livePollCmd(s *liveSession) tea.Cmd {
	return func() tea.Msg {
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.closed {
			return livePollMsg{id: s.id, err: fmt.Errorf("disconnected")}
		}
		events, err := s.d.PollEvents(120 * time.Millisecond)
		if err != nil {
			return livePollMsg{id: s.id, err: err}
		}
		msg := livePollMsg{id: s.id}
		for _, event := range events {
			msg.events = append(msg.events, event.String())
		}
		page, err := s.d.Page()
		if err != nil {
			msg.err = err
			return msg
		}
		msg.page = page
		flash, err := s.d.ReadVP(dwin.VPExternalFl, 1)
		if err != nil || len(flash) == 0 {
			msg.err = err
			return msg
		}
		msg.flash = flash[0]
		return msg
	}
}

func livePageCmd(s *liveSession, delta int) tea.Cmd {
	return func() tea.Msg {
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.closed {
			return liveActionMsg{id: s.id, err: fmt.Errorf("disconnected")}
		}
		page, err := s.d.Page()
		if err != nil {
			return liveActionMsg{id: s.id, err: err}
		}
		next := int(page) + delta
		if next < 0 {
			next = 0
		}
		if next > 255 {
			next = 255
		}
		if err := s.d.ShowPage(uint16(next), uint16(s.pageICL[next])); err != nil {
			return liveActionMsg{id: s.id, err: err}
		}
		return liveActionMsg{id: s.id, text: fmt.Sprintf("page -> %d", next)}
	}
}

func liveVPReadCmd(s *liveSession, vp uint16) tea.Cmd {
	return func() tea.Msg {
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.closed {
			return liveActionMsg{id: s.id, err: fmt.Errorf("disconnected")}
		}
		words, err := s.d.ReadVP(vp, 1)
		if err != nil {
			return liveActionMsg{id: s.id, err: err}
		}
		return liveActionMsg{id: s.id, text: fmt.Sprintf("read 0x%04X = 0x%04X", vp, words[0])}
	}
}

func liveVPWriteCmd(s *liveSession, vp, value uint16) tea.Cmd {
	return func() tea.Msg {
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.closed {
			return liveActionMsg{id: s.id, err: fmt.Errorf("disconnected")}
		}
		if err := s.d.WriteVP(vp, []uint16{value}); err != nil {
			return liveActionMsg{id: s.id, err: err}
		}
		return liveActionMsg{id: s.id, text: fmt.Sprintf("wrote 0x%04X = 0x%04X", vp, value)}
	}
}

func liveCurveCmd(s *liveSession) tea.Cmd {
	return func() tea.Msg {
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.closed {
			return liveActionMsg{id: s.id, err: fmt.Errorf("disconnected")}
		}
		a := make([]uint16, 32)
		b := make([]uint16, 32)
		for i := range a {
			a[i] = uint16(100 + (i*37)%800)
			b[i] = uint16(900 - (i*29)%800)
		}
		if err := s.d.WriteCurve(0x01, a); err != nil {
			return liveActionMsg{id: s.id, err: err}
		}
		if err := s.d.WriteCurve(0x02, b); err != nil {
			return liveActionMsg{id: s.id, err: err}
		}
		return liveActionMsg{id: s.id, text: "pushed 32 samples to channels 0 and 1"}
	}
}

func liveStatusCmd(s *liveSession) tea.Cmd {
	return func() tea.Msg {
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.closed {
			return liveStatusMsg{id: s.id, err: fmt.Errorf("disconnected")}
		}
		info, err := readLiveInfo(s.d, s.port)
		return liveStatusMsg{id: s.id, info: info, err: err}
	}
}

func closeLiveCmd(s *liveSession) tea.Cmd {
	return func() tea.Msg {
		s.close()
		return nil
	}
}

func waitFlash(ch <-chan flashEvent) tea.Cmd {
	return func() tea.Msg {
		event, ok := <-ch
		if !ok {
			return flashEvent{final: true}
		}
		return event
	}
}

// beginFlash compiles the in-memory document and starts the UART upload in the
// background. It never builds implicitly: f is the only flash path.
func (m *model) beginFlash(port string) tea.Cmd {
	blob, err := m.doc.Marshal()
	if err != nil {
		m.fail(err)
		return nil
	}
	project, err := compileProject(blob, m.dir)
	if err != nil {
		m.fail(fmt.Errorf("compile: %w", err))
		return nil
	}
	ch := make(chan flashEvent, 512)
	m.flashCh = ch
	m.busy = true
	m.ok("flashing %s…", port)
	go runFlash(project, port, ch)
	return waitFlash(ch)
}

func runFlash(project *adv.Project, port string, ch chan flashEvent) {
	defer close(ch)
	send := func(event flashEvent) {
		select {
		case ch <- event:
		case <-time.After(2 * time.Second):
		}
	}
	var t dwin.Transport
	if isFakePort(port) {
		t = newFakePanel(project.Width, project.Height)
	} else {
		var err error
		t, err = serial.Open(port, 115200)
		if err != nil {
			send(flashEvent{final: true, err: err})
			return
		}
	}
	d := dwin.New(t)
	defer d.Close()
	d.Timeout = 2 * time.Second
	// UploadWithProgress guards with WaitIdle, freezes the GUI, writes 14.bin,
	// resets and waits for the panel before updating the remaining slots.
	kept, err := adv.UploadWithProgress(d, project, 0, func(done, total int) {
		select {
		case ch <- flashEvent{done: done, total: total}:
		default:
		}
	})
	if err != nil {
		send(flashEvent{final: true, err: err})
		return
	}
	if !d.WaitReady(15 * time.Second) {
		send(flashEvent{final: true, err: fmt.Errorf("panel did not answer after reset")})
		return
	}
	send(flashEvent{final: true, kept: kept})
}

func parseVP(s string) (uint16, error) {
	raw := strings.ToLower(strings.TrimSpace(s))
	if raw == "" {
		return 0, fmt.Errorf("empty VP/value")
	}
	hex := strings.HasPrefix(raw, "0x") || strings.ContainsAny(raw, "abcdef")
	raw = strings.TrimPrefix(raw, "0x")
	base := 10
	if hex {
		base = 16
	}
	n, err := strconv.ParseUint(raw, base, 16)
	if err != nil {
		return 0, fmt.Errorf("bad VP/value %q", s)
	}
	return uint16(n), nil
}
