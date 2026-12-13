package main

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/softovick/dgus-tui/internal/doc"
)

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.clamp()
		cmd := m.refreshPreview()
		return m, cmd
	case previewMsg:
		if msg.gen != m.previewGen {
			return m, nil
		}
		if msg.err != nil {
			m.previewImg = nil
			m.previewErr = msg.err.Error()
			return m, nil
		}
		m.previewImg = msg.img
		m.previewErr = ""
		return m, nil
	case autoPreviewMsg:
		if msg.gen != m.previewGen {
			return m, nil
		}
		return m, m.previewCmd(msg.gen)
	case buildMsg:
		m.busy = false
		if msg.err != nil {
			m.fail(msg.err)
			return m, nil
		}
		text := fmt.Sprintf("built %d files into out/DWIN_SET", msg.files)
		if msg.disk != "" {
			text += "; disk image " + msg.disk
		}
		m.ok("%s", text)
		return m, nil
	case flashEvent:
		cmd := m.handleFlashEvent(msg)
		return m, cmd
	case liveConnectedMsg:
		cmd := m.handleLiveConnected(msg)
		return m, cmd
	case livePollMsg:
		cmd := m.handleLivePoll(msg)
		return m, cmd
	case liveTickMsg:
		if m.live != nil && m.live.id == msg.id {
			return m, livePollCmd(m.live)
		}
		return m, nil
	case liveStatusMsg:
		if m.live != nil && m.live.id == msg.id {
			if msg.err != nil {
				m.fail(msg.err)
			} else {
				m.liveInfo = msg.info
				m.statusErr = false
				m.status = "live: status refreshed"
			}
		}
		return m, nil
	case liveActionMsg:
		if m.live != nil && m.live.id == msg.id {
			m.addLiveEvents([]string{msg.text})
			if msg.err != nil {
				m.statusErr = true
				m.status = "live: " + msg.err.Error()
			} else {
				m.statusErr = false
				m.status = "live: " + msg.text
			}
		}
		return m, nil
	case tea.KeyMsg:
		return m.handleKey(msg)
	}
	return m, nil
}

func (m model) handleKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	if m.prompt != nil {
		return m.handlePromptKey(msg)
	}
	if m.livePanel {
		return m.handleLiveKey(msg)
	}
	if m.projectPanel {
		return m.handleProjectKey(msg)
	}
	return m.handleNormalKey(msg)
}

func (m model) handlePromptKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.Type {
	case tea.KeyEsc:
		m.prompt = nil
		m.ok("cancelled")
		return m, nil
	case tea.KeyEnter:
		return m.submitPrompt()
	case tea.KeyBackspace:
		if m.prompt != nil {
			runes := []rune(m.prompt.value)
			if len(runes) > 0 {
				m.prompt.value = string(runes[:len(runes)-1])
			}
		}
		return m, nil
	case tea.KeyRunes:
		if m.prompt != nil {
			m.prompt.value += string(msg.Runes)
		}
		return m, nil
	case tea.KeySpace:
		if m.prompt != nil {
			m.prompt.value += " "
		}
		return m, nil
	case tea.KeyCtrlU:
		if m.prompt != nil {
			m.prompt.value = ""
		}
		return m, nil
	}
	return m, nil
}

func (m model) submitPrompt() (tea.Model, tea.Cmd) {
	p := m.prompt
	m.prompt = nil
	if p == nil {
		return m, nil
	}
	switch p.kind {
	case promptAddPage:
		id, err := strconv.Atoi(strings.TrimSpace(p.value))
		if err != nil {
			m.fail(fmt.Errorf("page id must be a number: %w", err))
			return m, nil
		}
		idx, err := m.doc.AddPage(id)
		if err != nil {
			m.fail(err)
			return m, nil
		}
		m.pageIdx, m.widgetIdx, m.fieldIdx = idx, 0, 0
		m.focus = focusPages
		m.ok("added page %d; press i to choose its background", id)
		return m, m.changed()

	case promptPageImage:
		path := strings.TrimSpace(p.value)
		if err := m.doc.SetPageImage(m.pageIdx, path); err != nil {
			m.fail(err)
			return m, nil
		}
		if path == "" {
			m.ok("page %d: background cleared", m.pageID())
		} else {
			m.ok("page %d: background is %s", m.pageID(), path)
		}
		return m, m.changed()

	case promptEditField:
		w, ok := m.selectedWidget()
		if !ok {
			m.fail(fmt.Errorf("no widget selected"))
			return m, nil
		}
		fields := m.fields()
		if m.fieldIdx < 0 || m.fieldIdx >= len(fields) {
			m.fail(fmt.Errorf("no field selected"))
			return m, nil
		}
		key := fields[m.fieldIdx].Key
		value, err := doc.ParseValue(p.value)
		if err != nil {
			m.fail(fmt.Errorf("field %s: %w", key, err))
			return m, nil
		}
		if err := m.doc.SetWidgetField(m.pageIdx, w.Kind, w.Index, key, value); err != nil {
			m.fail(err)
			return m, nil
		}
		m.ok("set %s = %s", key, doc.Compact(value))
		return m, m.changed()

	case promptProjectSetting:
		key := projectFields[m.settingIdx].Key
		value := strings.TrimSpace(p.value)
		var parsed any = value
		if key == "auto_split" {
			v, err := strconv.ParseBool(value)
			if err != nil {
				m.fail(fmt.Errorf("auto_split: use true or false"))
				return m, nil
			}
			parsed = v
		} else if key != "image_limit" {
			n, err := strconv.Atoi(value)
			if err != nil {
				m.fail(fmt.Errorf("%s: use a number", key))
				return m, nil
			}
			parsed = n
		}
		if err := m.doc.SetProjectValue(key, parsed); err != nil {
			m.fail(err)
			return m, nil
		}
		m.ok("project %s = %v", key, parsed)
		return m, m.changed()

	case promptFontTTF:
		path := strings.TrimSpace(p.value)
		if path == "" {
			m.fail(fmt.Errorf("TTF path is required"))
			return m, nil
		}
		m.fontTTF = path
		m.openPrompt(promptFontParams, "font id width height", "30 14 16", "id 8..255, cell WxH 8..64")
		return m, nil

	case promptFontParams:
		parts := strings.Fields(p.value)
		if len(parts) != 3 {
			m.fail(fmt.Errorf("expected: id width height"))
			return m, nil
		}
		id, err1 := strconv.Atoi(parts[0])
		w, err2 := strconv.Atoi(parts[1])
		h, err3 := strconv.Atoi(parts[2])
		if err1 != nil || err2 != nil || err3 != nil {
			m.fail(fmt.Errorf("id, width and height must be numbers"))
			return m, nil
		}
		if id < 1 || id > 255 || w < 8 || h < 8 || w > 64 || h > 64 {
			m.fail(fmt.Errorf("font id 1..255, cell 8..64"))
			return m, nil
		}
		for _, key := range []string{"background_icl", "background_icl2", "icon_icl"} {
			if v, ok := m.doc.ProjectValue(key).(int); ok && v == id {
				m.fail(fmt.Errorf("font id %d is already used by %s", id, key))
				return m, nil
			}
		}
		ttf := m.fontTTF
		if filepath.IsAbs(ttf) {
			dir := filepath.Join(m.dir, "assets")
			if err := os.MkdirAll(dir, 0o755); err != nil {
				m.fail(err)
				return m, nil
			}
			name := filepath.Base(ttf)
			dst := filepath.Join(dir, name)
			data, err := os.ReadFile(ttf)
			if err != nil {
				m.fail(err)
				return m, nil
			}
			if err := os.WriteFile(dst, data, 0o644); err != nil {
				m.fail(err)
				return m, nil
			}
			ttf = "assets/" + name
		}
		if err := m.doc.AddFont(id, ttf, w, h); err != nil {
			m.fail(err)
			return m, nil
		}
		m.ok("font %d: TTF added; b builds %02d_font.bin", id, id)
		return m, m.changed()

	case promptFlashPort:
		port := strings.TrimSpace(p.value)
		if port == "" {
			m.fail(fmt.Errorf("serial port is required"))
			return m, nil
		}
		if m.busy {
			m.ok("busy: wait for the current operation")
			return m, nil
		}
		cmd := m.beginFlash(port)
		return m, cmd

	case promptLivePort:
		port := strings.TrimSpace(p.value)
		if port == "" {
			m.fail(fmt.Errorf("serial port is required"))
			return m, nil
		}
		m.liveNextID++
		m.liveInfo = liveInfo{port: port}
		m.ok("connecting to %s…", port)
		w, h := m.doc.Screen()
		return m, liveConnectCmd(port, m.liveNextID, m.doc.PageICLs(), w, h)

	case promptVPRead:
		if m.live == nil {
			m.fail(fmt.Errorf("not connected"))
			return m, nil
		}
		vp, err := parseVP(p.value)
		if err != nil {
			m.fail(err)
			return m, nil
		}
		m.ok("reading 0x%04X…", vp)
		return m, liveVPReadCmd(m.live, vp)

	case promptVPWrite:
		if m.live == nil {
			m.fail(fmt.Errorf("not connected"))
			return m, nil
		}
		parts := strings.Fields(p.value)
		if len(parts) != 2 {
			m.fail(fmt.Errorf("expected: VP VALUE"))
			return m, nil
		}
		vp, err := parseVP(parts[0])
		if err != nil {
			m.fail(err)
			return m, nil
		}
		value, err := parseVP(parts[1])
		if err != nil {
			m.fail(err)
			return m, nil
		}
		m.ok("writing 0x%04X = 0x%04X…", vp, value)
		return m, liveVPWriteCmd(m.live, vp, value)
	}
	return m, nil
}

func (m model) handleNormalKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "ctrl+c", "q":
		return m.quit()
	case "tab":
		m.focus = (m.focus + 1) % 3
		return m, nil
	case "shift+tab":
		m.focus = (m.focus + 2) % 3
		return m, nil
	case "up", "k":
		cmd := m.move(-1)
		return m, cmd
	case "down", "j":
		cmd := m.move(1)
		return m, cmd
	case "pgup":
		cmd := m.move(-5)
		return m, cmd
	case "pgdown":
		cmd := m.move(5)
		return m, cmd
	case "enter":
		return m.enter()
	case "a":
		return m, m.addWidget("display", map[string]any{
			"type": "text", "vp": 0, "x": 16, "y": 16, "color": "#ffffff",
			"size": 16, "size_y": 16, "lib": 0, "encode": 2,
			"box": []any{16, 16, 180, 48}, "length": 20,
		})
	case "A":
		return m, m.addWidget("display", map[string]any{
			"type": "data", "vp": 0x6500, "x": 16, "y": 48, "color": "#ffffff",
			"size": 24, "digits": 4, "decimals": 0, "var_type": 0, "align": "left",
		})
	case "x":
		return m.deleteSelected()
	case "c":
		return m.duplicateSelected()
	case "n":
		m.openPrompt(promptAddPage, "new page id",
			strconv.Itoa(m.doc.NextPageID()), "0..255, unique")
		return m, nil
	case "i":
		m.openPrompt(promptPageImage, "page background",
			m.doc.PageImage(m.pageIdx), m.backgroundHint())
		return m, nil
	case "r", "f5":
		m.ok("rendering preview…")
		cmd := m.refreshPreview()
		return m, cmd
	case "s":
		return m.save()
	case "b":
		return m.build(false)
	case "d":
		return m.build(true)
	case "f":
		if m.emulator {
			return m, m.beginFlash("fake")
		}
		m.openPrompt(promptFlashPort, "serial port", "",
			"e.g. COM3, /dev/ttyUSB0, or fake; candidates: "+strings.Join(serialCandidates(), " "))
		return m, nil
	case "p":
		m.projectPanel = !m.projectPanel
		m.settingIdx = 0
		if m.projectPanel {
			m.ok("project settings: ↑/↓ select, enter edit, p/esc close")
		}
		return m, nil
	case "g":
		m.openPrompt(promptFontTTF, "font TTF", "",
			"path to a .ttf; then id width height")
		return m, nil
	case "l":
		m.livePanel = true
		m.ok("live panel: c connect, x disconnect, ←/→ page, v read VP, w write VP, d curves, l close")
		return m, nil
	}
	return m, nil
}

type projectField struct {
	Key, Label, Kind, Default string
}

var projectFields = []projectField{
	{"jpeg_quality", "JPEG quality", "number", "90"},
	{"jpeg_quality_icons", "icon quality", "number", "90"},
	{"jpeg_min_quality", "minimum quality", "number", "60"},
	{"image_limit", "image limit", "text", "t5l1"},
	{"auto_split", "auto split", "bool", "false"},
}

func (m *model) projectValue(key, fallback string) string {
	v := m.doc.ProjectValue(key)
	if v == nil {
		return fallback
	}
	return fmt.Sprint(v)
}

func (m model) handleProjectKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "ctrl+c":
		return m.quit()
	case "esc", "p":
		m.projectPanel = false
		m.ok("project settings closed")
		return m, nil
	case "up", "k":
		if m.settingIdx > 0 {
			m.settingIdx--
		}
		return m, nil
	case "down", "j":
		if m.settingIdx < len(projectFields)-1 {
			m.settingIdx++
		}
		return m, nil
	case "enter":
		field := projectFields[m.settingIdx]
		m.openPrompt(promptProjectSetting, field.Label,
			m.projectValue(field.Key, field.Default), field.Kind)
		return m, nil
	}
	return m, nil
}

func (m model) handleLiveKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "ctrl+c", "q":
		return m.quit()
	case "esc", "l":
		m.livePanel = false
		m.liveNextID++
		s := m.live
		m.live = nil
		m.liveInfo = liveInfo{}
		m.liveEvents = nil
		m.ok("live panel closed")
		if s != nil {
			return m, closeLiveCmd(s)
		}
		return m, nil
	case "c":
		if m.emulator {
			m.liveNextID++
			m.liveInfo = liveInfo{port: "fake"}
			w, h := m.doc.Screen()
			return m, liveConnectCmd("fake", m.liveNextID, m.doc.PageICLs(), w, h)
		}
		m.openPrompt(promptLivePort, "serial port", "",
			"e.g. COM3, /dev/ttyUSB0, or fake; candidates: "+strings.Join(serialCandidates(), " "))
		return m, nil
	case "x":
		if m.live == nil {
			m.ok("live: already disconnected")
			return m, nil
		}
		m.liveNextID++
		s := m.live
		m.live = nil
		m.liveInfo = liveInfo{}
		m.liveEvents = nil
		m.ok("disconnected")
		return m, closeLiveCmd(s)
	case "n", "right":
		if m.live == nil {
			m.ok("live: connect first (c)")
			return m, nil
		}
		m.ok("live: next page…")
		return m, livePageCmd(m.live, 1)
	case "p", "left":
		if m.live == nil {
			m.ok("live: connect first (c)")
			return m, nil
		}
		m.ok("live: previous page…")
		return m, livePageCmd(m.live, -1)
	case "v":
		if m.live == nil {
			m.ok("live: connect first (c)")
			return m, nil
		}
		m.openPrompt(promptVPRead, "read VP", "0x0000", "hex (0x prefix) or decimal")
		return m, nil
	case "w":
		if m.live == nil {
			m.ok("live: connect first (c)")
			return m, nil
		}
		m.openPrompt(promptVPWrite, "write VP", "0x0000 0x0000", "VP VALUE")
		return m, nil
	case "d":
		if m.live == nil {
			m.ok("live: connect first (c)")
			return m, nil
		}
		m.ok("live: pushing curve demo…")
		return m, liveCurveCmd(m.live)
	case "r":
		if m.live == nil {
			m.ok("live: connect first (c)")
			return m, nil
		}
		return m, liveStatusCmd(m.live)
	}
	return m, nil
}

func (m *model) move(delta int) tea.Cmd {
	switch m.focus {
	case focusPages:
		m.pageIdx += delta
		m.widgetIdx, m.fieldIdx = 0, 0
		m.clamp()
		m.ok("page %d", m.pageID())
		return m.refreshPreview()
	case focusWidgets:
		m.widgetIdx += delta
		m.fieldIdx = 0
		m.clamp()
		return nil
	case focusInspector:
		m.fieldIdx += delta
		m.clamp()
		return nil
	}
	return nil
}

func (m model) enter() (tea.Model, tea.Cmd) {
	switch m.focus {
	case focusPages:
		m.focus = focusWidgets
		m.widgetIdx, m.fieldIdx = 0, 0
		m.clamp()
	case focusWidgets:
		if len(m.fields()) > 0 {
			m.focus = focusInspector
			m.fieldIdx = 0
		}
	case focusInspector:
		fields := m.fields()
		if m.fieldIdx < 0 || m.fieldIdx >= len(fields) {
			return m, nil
		}
		field := fields[m.fieldIdx]
		m.openPrompt(promptEditField, "edit "+field.Key,
			doc.EditText(field.Value), "YAML value; box/area: [x0, y0, x1, y1]")
	}
	return m, nil
}

func (m model) deleteSelected() (tea.Model, tea.Cmd) {
	if m.focus == focusPages {
		if err := m.doc.RemovePage(m.pageIdx); err != nil {
			m.fail(err)
			return m, nil
		}
		m.clamp()
		m.ok("page deleted")
		return m, m.changed()
	}
	w, ok := m.selectedWidget()
	if !ok {
		m.ok("no widget selected")
		return m, nil
	}
	if err := m.doc.RemoveWidget(m.pageIdx, w.Kind, w.Index); err != nil {
		m.fail(err)
		return m, nil
	}
	m.clamp()
	m.ok("removed %s widget", w.Kind)
	return m, m.changed()
}

func (m model) duplicateSelected() (tea.Model, tea.Cmd) {
	if m.focus == focusPages {
		idx, err := m.doc.DuplicatePage(m.pageIdx)
		if err != nil {
			m.fail(err)
			return m, nil
		}
		m.pageIdx, m.widgetIdx, m.fieldIdx = idx, 0, 0
		m.ok("duplicated page")
		return m, m.changed()
	}
	w, ok := m.selectedWidget()
	if !ok {
		m.ok("no widget selected")
		return m, nil
	}
	copyWidget, err := m.doc.DuplicateWidget(m.pageIdx, w.Kind, w.Index)
	if err != nil {
		m.fail(err)
		return m, nil
	}
	m.selectWidget(copyWidget.Kind, copyWidget.Index)
	m.ok("duplicated %s widget", copyWidget.Kind)
	return m, m.changed()
}

func (m model) save() (tea.Model, tea.Cmd) {
	if err := m.doc.Save(m.doc.Path); err != nil {
		m.fail(err)
		return m, nil
	}
	m.dirty = false
	m.quitArmed = false
	m.ok("saved %s — canonical YAML: comments are lost, unknown fields are kept", m.doc.Path)
	return m, nil
}

func (m model) build(disk bool) (tea.Model, tea.Cmd) {
	if m.busy {
		m.ok("busy: wait for the current operation")
		return m, nil
	}
	blob, err := m.doc.Marshal()
	if err != nil {
		m.fail(err)
		return m, nil
	}
	m.busy = true
	m.ok("building DWIN_SET…")
	return m, buildCmd(blob, m.dir, disk)
}

func (m model) quit() (tea.Model, tea.Cmd) {
	if m.busy {
		m.ok("flash/build in progress; wait before quitting")
		return m, nil
	}
	if m.dirty && !m.quitArmed {
		m.quitArmed = true
		m.status = "unsaved changes: press q again to quit, s to save"
		m.statusErr = true
		return m, nil
	}
	if m.live != nil {
		m.live.close()
		m.live = nil
	}
	return m, tea.Quit
}

func (m *model) handleFlashEvent(e flashEvent) tea.Cmd {
	if e.final {
		m.busy = false
		m.flashCh = nil
		if e.err != nil {
			m.fail(e.err)
			return nil
		}
		text := "flashed and reset"
		if len(e.kept) > 0 {
			text += fmt.Sprintf("; kept slots %v", e.kept)
		}
		m.ok("%s", text)
		return nil
	}
	m.statusErr = false
	if e.total > 0 {
		m.status = fmt.Sprintf("flashing… %d/%d bytes", e.done, e.total)
	} else {
		m.status = "flashing…"
	}
	if m.flashCh == nil {
		return nil
	}
	return waitFlash(m.flashCh)
}

func (m *model) handleLiveConnected(msg liveConnectedMsg) tea.Cmd {
	if msg.id != m.liveNextID || !m.livePanel {
		if msg.session != nil {
			return closeLiveCmd(msg.session)
		}
		return nil
	}
	if msg.err != nil {
		m.fail(msg.err)
		return nil
	}
	m.live = msg.session
	m.liveInfo = msg.info
	m.liveEvents = nil
	m.ok("connected to %s", msg.info.port)
	return liveTickCmd(msg.id)
}

func (m *model) handleLivePoll(msg livePollMsg) tea.Cmd {
	if m.live == nil || m.live.id != msg.id {
		return nil
	}
	if msg.err == nil {
		m.liveInfo.page = msg.page
		m.liveInfo.flash = msg.flash
	}
	m.addLiveEvents(msg.events)
	if msg.err != nil {
		m.addLiveEvents([]string{"poll: " + msg.err.Error()})
	}
	return liveTickCmd(msg.id)
}

func (m *model) addLiveEvents(lines []string) {
	if len(lines) == 0 {
		return
	}
	m.liveEvents = append(m.liveEvents, lines...)
	if len(m.liveEvents) > 8 {
		m.liveEvents = m.liveEvents[len(m.liveEvents)-8:]
	}
}

func (m *model) pageID() int {
	p, ok := m.page()
	if !ok {
		return -1
	}
	if id, ok := p["id"].(int); ok {
		return id
	}
	return m.pageIdx
}

func (m *model) backgroundHint() string {
	bg := m.doc.Backgrounds()
	if len(bg) == 0 {
		return "no libraries.background entries; path is relative to the project dir"
	}
	ids := make([]int, 0, len(bg))
	for id := range bg {
		ids = append(ids, id)
	}
	sort.Ints(ids)
	parts := make([]string, 0, len(ids))
	for _, id := range ids {
		parts = append(parts, fmt.Sprintf("%d=%s", id, bg[id]))
	}
	return "libraries.background: " + strings.Join(parts, "  ")
}
