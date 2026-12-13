package main

import (
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/softovick/dwin-go/dwin/adv"
)

var selectionColor = color.RGBA{R: 0xFF, G: 0x2D, B: 0x95, A: 0xFF}

func (m model) previewCmd(gen int) tea.Cmd {
	blob, err := m.doc.Marshal()
	if err != nil {
		return func() tea.Msg { return previewMsg{gen: gen, err: err} }
	}
	dir := m.dir
	pageID := m.pageID()
	width := m.previewWidth()
	return func() tea.Msg {
		img, err := buildPreview(blob, dir, pageID, width)
		return previewMsg{gen: gen, img: img, err: err}
	}
}

// buildPreview compiles a temp copy of the document and returns the compiler's own
// preview/page<id>.png scaled to width pixels. The temp YAML lives in the project
// directory so relative asset paths resolve exactly as they do for a real build.
func buildPreview(blob []byte, dir string, pageID, width int) (*image.RGBA, error) {
	tmpYAML, err := os.CreateTemp(dir, ".dgus-tui-*.yaml")
	if err != nil {
		return nil, err
	}
	yamlPath := tmpYAML.Name()
	defer os.Remove(yamlPath)
	if _, err := tmpYAML.Write(blob); err != nil {
		tmpYAML.Close()
		return nil, err
	}
	if err := tmpYAML.Close(); err != nil {
		return nil, err
	}

	project, err := adv.LoadProject(yamlPath)
	if err != nil {
		return nil, err
	}
	outDir, err := os.MkdirTemp("", "dgus-tui-preview-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(outDir)
	if _, err := adv.WriteDWINSet(project, filepath.Join(outDir, "DWIN_SET")); err != nil {
		return nil, err
	}

	path := filepath.Join(outDir, "preview", fmt.Sprintf("page%d.png", pageID))
	f, err := os.Open(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, fmt.Errorf("page %d has no background image; press i to set one", pageID)
		}
		return nil, err
	}
	defer f.Close()
	src, err := png.Decode(f)
	if err != nil {
		return nil, err
	}
	return scaleNearest(src, width), nil
}

func scaleNearest(src image.Image, width int) *image.RGBA {
	b := src.Bounds()
	if b.Dx() <= 0 || b.Dy() <= 0 {
		return image.NewRGBA(image.Rect(0, 0, width, 2))
	}
	if width < 1 {
		width = 1
	}
	height := b.Dy() * width / b.Dx()
	if height < 2 {
		height = 2
	}
	dst := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := range height {
		sy := b.Min.Y + y*b.Dy()/height
		for x := range width {
			sx := b.Min.X + x*b.Dx()/width
			dst.Set(x, y, src.At(sx, sy))
		}
	}
	return dst
}

// previewWidth fits the preview into the third pane and leaves room for the inspector.
func (m model) previewWidth() int {
	pane := m.width - pagesPaneWidth - widgetsPaneWidth - 12
	if pane < 16 {
		pane = 16
	}
	screenW, screenH := m.doc.Screen()
	rows := (m.height - 14) / 2
	if rows < 5 {
		rows = 5
	}
	width := rows * 2 * screenW / screenH
	if width > pane {
		width = pane
	}
	if width > 96 {
		width = 96
	}
	if width < 16 {
		width = 16
	}
	return width
}

// renderPreview converts an RGBA image to truecolor half blocks, outlining rect.
func renderPreview(img *image.RGBA, rect [4]int) string {
	bounds := img.Bounds()
	var sb strings.Builder
	sb.Grow(bounds.Dx() * (bounds.Dy()/2 + 1) * 16)
	for y := bounds.Min.Y; y < bounds.Max.Y; y += 2 {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			top := img.RGBAAt(x, y)
			bottom := color.RGBA{}
			if y+1 < bounds.Max.Y {
				bottom = img.RGBAAt(x, y+1)
			}
			if inRectBorder(x, y, rect) {
				top = selectionColor
			}
			if y+1 < bounds.Max.Y && inRectBorder(x, y+1, rect) {
				bottom = selectionColor
			}
			sb.WriteString("\x1b[38;2;")
			sb.WriteString(strconv.Itoa(int(top.R)))
			sb.WriteByte(';')
			sb.WriteString(strconv.Itoa(int(top.G)))
			sb.WriteByte(';')
			sb.WriteString(strconv.Itoa(int(top.B)))
			sb.WriteString("m\x1b[48;2;")
			sb.WriteString(strconv.Itoa(int(bottom.R)))
			sb.WriteByte(';')
			sb.WriteString(strconv.Itoa(int(bottom.G)))
			sb.WriteByte(';')
			sb.WriteString(strconv.Itoa(int(bottom.B)))
			sb.WriteString("m▀")
		}
		sb.WriteString("\x1b[0m\n")
	}
	return strings.TrimSuffix(sb.String(), "\n")
}

func (m model) previewRect(img *image.RGBA) [4]int {
	w, ok := m.selectedWidget()
	if !ok {
		return [4]int{}
	}
	x0, y0, x1, y1, ok := widgetBounds(w.Data)
	if !ok {
		return [4]int{}
	}
	screenW, screenH := m.doc.Screen()
	imgW, imgH := img.Bounds().Dx(), img.Bounds().Dy()
	if screenW <= 0 || screenH <= 0 || imgW <= 0 || imgH <= 0 {
		return [4]int{}
	}
	sx := float64(imgW) / float64(screenW)
	sy := float64(imgH) / float64(screenH)
	rect := [4]int{
		int(float64(x0) * sx), int(float64(y0) * sy),
		int(float64(x1) * sx), int(float64(y1) * sy),
	}
	if rect[0] < 0 {
		rect[0] = 0
	}
	if rect[1] < 0 {
		rect[1] = 0
	}
	if rect[2] >= imgW {
		rect[2] = imgW - 1
	}
	if rect[3] >= imgH {
		rect[3] = imgH - 1
	}
	if rect[2] < rect[0] || rect[3] < rect[1] {
		return [4]int{}
	}
	return rect
}

func widgetBounds(w map[string]any) (int, int, int, int, bool) {
	for _, key := range []string{"box", "area"} {
		list, ok := w[key].([]any)
		if !ok || len(list) != 4 {
			continue
		}
		x0, ok0 := num(list[0])
		y0, ok1 := num(list[1])
		x1, ok2 := num(list[2])
		y1, ok3 := num(list[3])
		if ok0 && ok1 && ok2 && ok3 {
			return x0, y0, x1, y1, true
		}
	}
	x, okx := num(w["x"])
	y, oky := num(w["y"])
	if !okx || !oky {
		return 0, 0, 0, 0, false
	}
	width, height := 40, 20
	if n, ok := num(w["size"]); ok && n > 0 {
		width, height = n*2, n
	}
	if n, ok := num(w["size_y"]); ok && n > 0 {
		height = n
	}
	if n, ok := num(w["length"]); ok && n > 0 && n*8 > width {
		width = n * 8
	}
	return x, y, x + width, y + height, true
}

func inRectBorder(x, y int, rect [4]int) bool {
	if rect[2] <= rect[0] || rect[3] <= rect[1] {
		return false
	}
	if x < rect[0] || x > rect[2] || y < rect[1] || y > rect[3] {
		return false
	}
	return x == rect[0] || x == rect[2] || y == rect[1] || y == rect[3]
}

func num(v any) (int, bool) {
	switch t := v.(type) {
	case int:
		return t, true
	case int64:
		return int(t), true
	case float64:
		return int(t), true
	case string:
		n, err := strconv.Atoi(strings.TrimSpace(t))
		return n, err == nil
	}
	return 0, false
}

func buildCmd(blob []byte, dir string, disk bool) tea.Cmd {
	return func() tea.Msg {
		project, err := compileProject(blob, dir)
		if err != nil {
			return buildMsg{err: err}
		}
		out := filepath.Join(dir, "out")
		setDir := filepath.Join(out, "DWIN_SET")
		files, err := adv.WriteDWINSet(project, setDir)
		if err != nil {
			return buildMsg{err: err}
		}
		msg := buildMsg{files: len(files)}
		if disk {
			img := filepath.Join(out, "dwin.img")
			if err := adv.ImageFromDWINSet(setDir, img, 64); err != nil {
				return buildMsg{err: err}
			}
			msg.disk = img
		}
		return msg
	}
}

func compileProject(blob []byte, dir string) (*adv.Project, error) {
	f, err := os.CreateTemp(dir, ".dgus-tui-*.yaml")
	if err != nil {
		return nil, err
	}
	name := f.Name()
	defer os.Remove(name)
	if _, err := f.Write(blob); err != nil {
		f.Close()
		return nil, err
	}
	if err := f.Close(); err != nil {
		return nil, err
	}
	return adv.LoadProject(name)
}
