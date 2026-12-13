package main

import (
	"fmt"
	"image"
	"path/filepath"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/softovick/dgus-tui/internal/doc"
)

type focusPane int

const (
	focusPages focusPane = iota
	focusWidgets
	focusInspector
)

type promptKind int

const (
	promptNone promptKind = iota
	promptAddPage
	promptPageImage
	promptEditField
	promptFlashPort
	promptLivePort
	promptVPRead
	promptVPWrite
	promptProjectSetting
	promptFontTTF
	promptFontParams
)

type prompt struct {
	kind  promptKind
	title string
	value string
	hint  string
}

type autoPreviewMsg struct{ gen int }

type previewMsg struct {
	gen int
	img *image.RGBA
	err error
}

type buildMsg struct {
	err   error
	files int
	disk  string
}

type model struct {
	doc *doc.Document
	dir string

	width, height int
	focus         focusPane
	pageIdx       int
	widgetIdx     int
	fieldIdx      int

	status       string
	statusErr    bool
	dirty        bool
	busy         bool
	quitArmed    bool
	emulator     bool
	projectPanel bool
	settingIdx   int
	fontTTF      string

	prompt *prompt

	previewImg *image.RGBA
	previewGen int
	previewErr string

	live       *liveSession
	liveNextID int
	livePanel  bool
	liveInfo   liveInfo
	liveEvents []string

	flashCh chan flashEvent
}

func newModel(d *doc.Document) model {
	return model{
		doc:        d,
		dir:        filepath.Dir(d.Path),
		width:      100,
		height:     40,
		liveNextID: 1,
	}
}

func (m model) Init() tea.Cmd {
	m.previewGen++
	return m.previewCmd(m.previewGen)
}

// refreshPreview cancels a pending debounce and rebuilds now.
func (m *model) refreshPreview() tea.Cmd {
	m.previewGen++
	return m.previewCmd(m.previewGen)
}

// changed marks the document dirty and schedules a debounced preview rebuild.
func (m *model) changed() tea.Cmd {
	m.dirty = true
	m.previewGen++
	gen := m.previewGen
	return tea.Tick(250*time.Millisecond, func(time.Time) tea.Msg {
		return autoPreviewMsg{gen: gen}
	})
}

func (m *model) fail(err error) {
	if err == nil {
		return
	}
	m.status = "error: " + err.Error()
	m.statusErr = true
}

func (m *model) ok(format string, args ...any) {
	m.status = fmt.Sprintf(format, args...)
	m.statusErr = false
}

func (m *model) clamp() {
	pages := m.doc.PageCount()
	if pages == 0 {
		m.pageIdx = 0
		return
	}
	if m.pageIdx < 0 {
		m.pageIdx = 0
	}
	if m.pageIdx >= pages {
		m.pageIdx = pages - 1
	}
	ws, err := m.doc.Widgets(m.pageIdx)
	if err == nil {
		if m.widgetIdx < 0 {
			m.widgetIdx = 0
		}
		if m.widgetIdx >= len(ws) {
			m.widgetIdx = len(ws) - 1
		}
		if m.widgetIdx < 0 {
			m.widgetIdx = 0
		}
	}
	fields := m.fields()
	if m.fieldIdx < 0 {
		m.fieldIdx = 0
	}
	if m.fieldIdx >= len(fields) {
		m.fieldIdx = len(fields) - 1
	}
	if m.fieldIdx < 0 {
		m.fieldIdx = 0
	}
}

func (m *model) page() (map[string]any, bool) {
	p, err := m.doc.Page(m.pageIdx)
	if err != nil {
		return nil, false
	}
	return p, true
}

func (m *model) selectedWidget() (doc.Widget, bool) {
	ws, err := m.doc.Widgets(m.pageIdx)
	if err != nil || len(ws) == 0 {
		return doc.Widget{}, false
	}
	idx := m.widgetIdx
	if idx < 0 {
		idx = 0
	}
	if idx >= len(ws) {
		idx = len(ws) - 1
	}
	return ws[idx], true
}

func (m *model) fields() []doc.Field {
	w, ok := m.selectedWidget()
	if !ok {
		return nil
	}
	return doc.Fields(w.Data)
}

func (m *model) selectWidget(kind string, index int) {
	ws, err := m.doc.Widgets(m.pageIdx)
	if err != nil {
		return
	}
	for i, w := range ws {
		if w.Kind == kind && w.Index == index {
			m.widgetIdx = i
			m.fieldIdx = 0
			return
		}
	}
}

func (m *model) openPrompt(kind promptKind, title, value, hint string) {
	m.prompt = &prompt{kind: kind, title: title, value: value, hint: hint}
}

func (m *model) addWidget(kind string, w map[string]any) tea.Cmd {
	widget, err := m.doc.AddWidget(m.pageIdx, kind, w)
	if err != nil {
		m.fail(err)
		return nil
	}
	m.selectWidget(widget.Kind, widget.Index)
	m.focus = focusWidgets
	m.ok("added %s widget; Enter opens its fields", widget.Kind)
	return m.changed()
}
