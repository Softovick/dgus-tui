package main

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/charmbracelet/lipgloss"

	"github.com/softovick/dgus-tui/internal/doc"
)

const (
	pagesPaneWidth   = 22
	widgetsPaneWidth = 30
)

var (
	titleStyle = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#7aa2f7"))
	dimStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color("#7a8194"))
	errStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color("#f7768e"))
	okStyle    = lipgloss.NewStyle().Foreground(lipgloss.Color("#9ece6a"))
	selStyle   = lipgloss.NewStyle().Background(lipgloss.Color("#3d59a1")).Foreground(lipgloss.Color("#ffffff"))
	promptSty  = lipgloss.NewStyle().Foreground(lipgloss.Color("#e0af68"))
	liveBorder = lipgloss.NewStyle().
			Border(lipgloss.NormalBorder()).
			BorderForeground(lipgloss.Color("#3b4261"))
)

func (m model) View() string {
	if m.width <= 0 || m.height <= 0 {
		return "loading…"
	}
	liveHeight := 0
	live := ""
	if m.livePanel {
		liveHeight = m.height / 3
		if liveHeight > 12 {
			liveHeight = 12
		}
		if liveHeight < 6 {
			liveHeight = 6
		}
		live = m.viewLive(liveHeight)
	}
	projectHeight := 0
	project := ""
	if m.projectPanel {
		projectHeight = 8
		project = m.viewProject(projectHeight)
	}
	paneHeight := m.height - 3 - liveHeight - projectHeight
	if paneHeight < 8 {
		paneHeight = 8
	}
	contentHeight := paneHeight - 2
	previewWidth := m.previewWidth()

	panes := lipgloss.JoinHorizontal(lipgloss.Top,
		m.pane("Pages", m.viewPages(contentHeight-1), pagesPaneWidth, contentHeight, m.focus == focusPages),
		m.pane("Widgets", m.viewWidgets(contentHeight-1), widgetsPaneWidth, contentHeight, m.focus == focusWidgets),
		m.pane(m.previewTitle(), m.viewPreview(contentHeight-1), previewWidth, contentHeight, m.focus == focusInspector),
	)

	parts := []string{m.header(), panes}
	if m.livePanel {
		parts = append(parts, live)
	}
	if m.projectPanel {
		parts = append(parts, project)
	}
	parts = append(parts, m.helpLine(), m.statusLine())
	return strings.Join(parts, "\n")
}

func (m model) pane(title, body string, width, contentHeight int, focused bool) string {
	style := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color("#3b4261")).
		Width(width).
		Height(contentHeight)
	if focused {
		style = style.BorderForeground(lipgloss.Color("#7aa2f7"))
	}
	return style.Render(titleStyle.Render(clip(title, width)) + "\n" + body)
}

func (m model) header() string {
	mark := ""
	if m.dirty {
		mark = " ●"
	}
	project := ""
	if v := m.doc.ProjectVersion(); v != "" {
		project = " · project v" + v
	}
	line := "dgus-tui v" + version + project + " · " + m.doc.Name() + " · " + m.doc.Path + mark
	return titleStyle.Render("dgus-tui") + dimStyle.Render(clip(line[len("dgus-tui"):], m.width-8))
}

func (m model) previewTitle() string {
	return fmt.Sprintf("Preview · page %d", m.pageID())
}

func (m model) viewPages(rows int) string {
	if rows < 1 {
		return ""
	}
	count := m.doc.PageCount()
	if count == 0 {
		return dimStyle.Render("no pages")
	}
	start := 0
	if count > rows {
		start = m.pageIdx - rows/2
		if start < 0 {
			start = 0
		}
		if start > count-rows {
			start = count - rows
		}
	}
	lines := make([]string, 0, rows)
	for i := start; i < count && len(lines) < rows; i++ {
		page, err := m.doc.Page(i)
		if err != nil {
			continue
		}
		id, _ := num(page["id"])
		image := m.doc.PageImage(i)
		if image == "" {
			image = m.doc.Backgrounds()[id]
		}
		prefix := "  "
		if i == m.pageIdx {
			prefix = "▸ "
		}
		label := prefix + fmt.Sprintf("%d", id)
		if image != "" {
			label += " " + filepath.Base(image)
		}
		label = clip(label, pagesPaneWidth-1)
		switch {
		case i == m.pageIdx && m.focus == focusPages:
			lines = append(lines, selStyle.Render(label))
		case i == m.pageIdx:
			lines = append(lines, titleStyle.Render(label))
		default:
			lines = append(lines, label)
		}
	}
	return strings.Join(lines, "\n")
}

func (m model) viewWidgets(rows int) string {
	if rows < 1 {
		return ""
	}
	widgets, err := m.doc.Widgets(m.pageIdx)
	if err != nil {
		return errStyle.Render(clip(err.Error(), widgetsPaneWidth-1))
	}
	if len(widgets) == 0 {
		return dimStyle.Render("no widgets — a adds text")
	}
	start := 0
	if len(widgets) > rows {
		start = m.widgetIdx - rows/2
		if start < 0 {
			start = 0
		}
		if start > len(widgets)-rows {
			start = len(widgets) - rows
		}
	}
	lines := make([]string, 0, rows)
	for i := start; i < len(widgets) && len(lines) < rows; i++ {
		label := widgetLabel(widgets[i])
		prefix := "  "
		if i == m.widgetIdx {
			prefix = "▸ "
		}
		label = clip(prefix+label, widgetsPaneWidth-1)
		switch {
		case i == m.widgetIdx && m.focus == focusWidgets:
			lines = append(lines, selStyle.Render(label))
		case i == m.widgetIdx:
			lines = append(lines, titleStyle.Render(label))
		default:
			lines = append(lines, label)
		}
	}
	return strings.Join(lines, "\n")
}

func widgetLabel(w doc.Widget) string {
	kind := "D"
	if w.Kind == "touch" {
		kind = "T"
	}
	typ := fmt.Sprint(w.Data["type"])
	label := kind + " " + typ
	if lang, ok := w.Data["lang"].(string); ok && lang != "" {
		label += " " + lang
	} else if vp, ok := num(w.Data["vp"]); ok && vp != 0 {
		label += fmt.Sprintf(" 0x%04X", vp)
	}
	if page, ok := num(w.Data["page"]); ok {
		label += fmt.Sprintf(" →%d", page)
	}
	return label
}

func (m model) viewPreview(rows int) string {
	if rows < 1 {
		return ""
	}
	width := m.previewWidth()
	lines := make([]string, 0, rows)
	switch {
	case m.previewImg != nil:
		rendered := renderPreview(m.previewImg, m.previewRect(m.previewImg))
		lines = append(lines, strings.Split(rendered, "\n")...)
	case m.previewErr != "":
		for _, line := range wrap("preview: "+m.previewErr, width-1) {
			lines = append(lines, errStyle.Render(clip(line, width-1)))
		}
	default:
		lines = append(lines, dimStyle.Render(clip("no preview yet — r renders it", width-1)))
	}
	if len(lines) >= rows {
		return strings.Join(lines[:rows], "\n")
	}

	fields := m.fields()
	fieldRows := rows - len(lines) - 2
	if fieldRows < 1 {
		return strings.Join(lines, "\n")
	}
	widget, ok := m.selectedWidget()
	title := "Fields"
	if ok {
		title += " · " + widgetLabel(widget)
	}
	lines = append(lines, dimStyle.Render(clip("─ "+title, width-1)))
	if len(fields) == 0 {
		lines = append(lines, dimStyle.Render(clip("  no widget selected", width-1)))
		return strings.Join(lines, "\n")
	}
	start := 0
	if len(fields) > fieldRows {
		start = m.fieldIdx - fieldRows/2
		if start < 0 {
			start = 0
		}
		if start > len(fields)-fieldRows {
			start = len(fields) - fieldRows
		}
	}
	for i := start; i < len(fields) && len(lines) < rows; i++ {
		field := fields[i]
		line := clip("  "+field.Key+": "+doc.Compact(field.Value), width-1)
		if i == m.fieldIdx {
			if m.focus == focusInspector {
				lines = append(lines, selStyle.Render(line))
			} else {
				lines = append(lines, titleStyle.Render(line))
			}
			continue
		}
		lines = append(lines, line)
	}
	return strings.Join(lines, "\n")
}

func (m model) viewLive(height int) string {
	width := m.width - 4
	lines := make([]string, 0, height)
	if m.live == nil {
		lines = append(lines, dimStyle.Render(clip("not connected — c connects, esc closes", width)))
		if m.liveInfo.port != "" {
			lines = append(lines, "connecting to "+m.liveInfo.port+"…")
		}
	} else {
		lines = append(lines, titleStyle.Render(clip("Live · "+m.liveInfo.port+" · "+m.liveInfo.header(), width)))
	}
	lines = append(lines, dimStyle.Render(clip("events (last 8):", width)))
	if len(m.liveEvents) == 0 {
		lines = append(lines, dimStyle.Render(clip("  —", width)))
	} else {
		for _, event := range m.liveEvents {
			lines = append(lines, clip("  "+event, width))
		}
	}
	lines = append(lines, dimStyle.Render(clip(
		"c connect · x disconnect · ←/→ page · v read VP · w write VP · d curves · r status · l close",
		width)))
	limit := height - 2
	if limit < 1 {
		limit = 1
	}
	if len(lines) > limit {
		lines = lines[:limit]
	}
	return liveBorder.Width(width).Render(strings.Join(lines, "\n"))
}

func clipLines(text string, width, height int) string {
	lines := strings.Split(text, "\n")
	if len(lines) > height {
		lines = lines[:height]
	}
	for i := range lines {
		lines[i] = clip(lines[i], width)
	}
	return strings.Join(lines, "\n")
}

func (m model) viewProject(height int) string {
	lines := []string{titleStyle.Render("Project settings")}
	for i, field := range projectFields {
		value := m.projectValue(field.Key, field.Default)
		line := fmt.Sprintf("%-18s %s", field.Label, value)
		if i == m.settingIdx {
			line = selStyle.Render(line)
		}
		lines = append(lines, line)
	}
	body := strings.Join(lines, "\n")
	return liveBorder.Width(m.width - 2).Height(height).Render(clipLines(body, m.width-4, height-2))
}

func (m model) helpLine() string {
	switch {
	case m.prompt != nil:
		return promptSty.Render(clip("enter submit · esc cancel · ctrl+u clear", m.width))
	case m.livePanel:
		return dimStyle.Render(clip(
			"live: c connect · x disconnect · ←/→ page · v read · w write · d curves · l close · q quit", m.width))
	default:
		return dimStyle.Render(clip(
			"tab focus · ↑↓ move · enter edit · a text · A data · x del · c dup · n page · i image · "+
				"r preview · s save · b build · d disk · f flash · l live · p settings · g font · q quit", m.width))
	}
}

func (m model) statusLine() string {
	if m.prompt != nil {
		line := m.prompt.title + ": " + m.prompt.value + "▏"
		if m.prompt.hint != "" {
			line += "  (" + m.prompt.hint + ")"
		}
		return promptSty.Render(clip(line, m.width))
	}
	status := m.status
	if status == "" {
		status = "ready"
	}
	if m.busy {
		status = "⏳ " + status
	}
	if m.statusErr {
		return errStyle.Render(clip(status, m.width))
	}
	return okStyle.Render(clip(status, m.width))
}

func clip(s string, width int) string {
	if width <= 0 {
		return ""
	}
	runes := []rune(s)
	if len(runes) <= width {
		return s
	}
	if width == 1 {
		return string(runes[:1])
	}
	return string(runes[:width-1]) + "…"
}

func wrap(s string, width int) []string {
	if width < 8 {
		width = 8
	}
	var lines []string
	for len(s) > width {
		cut := strings.LastIndex(s[:width], " ")
		if cut < width/2 {
			cut = width
		}
		lines = append(lines, s[:cut])
		s = strings.TrimSpace(s[cut:])
	}
	if s != "" {
		lines = append(lines, s)
	}
	return lines
}
