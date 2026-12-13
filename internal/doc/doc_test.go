package doc

import (
	"os"
	"path/filepath"
	"testing"
)

func demoPath(t *testing.T) string {
	t.Helper()
	path := filepath.Join("..", "..", "..", "dwin-go", "demo", "project.yaml")
	if _, err := os.Stat(path); err != nil {
		t.Skipf("demo project not available: %v", err)
	}
	return path
}

func TestLoadDemo(t *testing.T) {
	d, err := Load(demoPath(t))
	if err != nil {
		t.Fatal(err)
	}
	if got := d.PageCount(); got < 4 {
		t.Fatalf("pages = %d, want at least 4", got)
	}
	page, err := d.Page(0)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := page["display"].([]any); !ok {
		t.Fatalf("page 0 display is %T, want a list", page["display"])
	}
	widgets, err := d.Widgets(0)
	if err != nil {
		t.Fatal(err)
	}
	if len(widgets) == 0 {
		t.Fatal("page 0 has no widgets")
	}
	if len(d.Backgrounds()) == 0 {
		t.Fatal("libraries.background did not load")
	}
	if _, err := d.Project(false); err != nil {
		t.Fatalf("project block: %v", err)
	}
	icls := d.PageICLs()
	if icls[0] != 32 || icls[2] != 33 {
		t.Fatalf("page ICLs = %v, want page 0 -> 32 and page 2 -> 33", icls)
	}
}

func TestPageAndWidgetEditsRoundTrip(t *testing.T) {
	d, err := Load(demoPath(t))
	if err != nil {
		t.Fatal(err)
	}
	const unknown = "x_dgus_tui_unknown"
	d.Root[unknown] = map[string]any{"keep": true, "n": 7}

	before := d.PageCount()
	added, err := d.AddPage(77)
	if err != nil {
		t.Fatal(err)
	}
	if d.PageCount() != before+1 {
		t.Fatalf("pages = %d, want %d", d.PageCount(), before+1)
	}
	if err := d.SetPageImage(added, "assets/lang0.png"); err != nil {
		t.Fatal(err)
	}
	if got := d.PageImage(added); got != "assets/lang0.png" {
		t.Fatalf("page image = %q", got)
	}
	if _, err := d.DuplicatePage(0); err != nil {
		t.Fatal(err)
	}
	if d.PageCount() != before+2 {
		t.Fatalf("pages after duplicate = %d, want %d", d.PageCount(), before+2)
	}
	if err := d.RemovePage(added); err != nil {
		t.Fatal(err)
	}
	if d.PageCount() != before+1 {
		t.Fatalf("pages after remove = %d, want %d", d.PageCount(), before+1)
	}

	widgets, err := d.Widgets(0)
	if err != nil {
		t.Fatal(err)
	}
	if len(widgets) == 0 {
		t.Fatal("page 0 has no widgets")
	}
	first := widgets[0]
	if err := d.SetWidgetField(0, first.Kind, first.Index, "x", 123); err != nil {
		t.Fatal(err)
	}

	out := filepath.Join(t.TempDir(), "project.yaml")
	if err := d.Save(out); err != nil {
		t.Fatal(err)
	}
	reloaded, err := Load(out)
	if err != nil {
		t.Fatal(err)
	}
	unknownMap, ok := reloaded.Root[unknown].(map[string]any)
	if !ok {
		t.Fatalf("unknown key lost: %T", reloaded.Root[unknown])
	}
	if keep, ok := unknownMap["keep"].(bool); !ok || !keep {
		t.Fatalf("unknown key content lost: %#v", unknownMap)
	}
	widgets, err = reloaded.Widgets(0)
	if err != nil {
		t.Fatal(err)
	}
	if len(widgets) == 0 {
		t.Fatal("page 0 widgets lost")
	}
	x, ok := widgets[0].Data["x"].(int)
	if !ok || x != 123 {
		t.Fatalf("x after reload = %#v (%T)", widgets[0].Data["x"], widgets[0].Data["x"])
	}
}

func TestParseValueAndEditText(t *testing.T) {
	color, err := ParseValue("#ffffff")
	if err != nil {
		t.Fatal(err)
	}
	if color != "#ffffff" {
		t.Fatalf("bare colour = %#v, want a string", color)
	}
	list, err := ParseValue("[1, 2, 3]")
	if err != nil {
		t.Fatal(err)
	}
	values, ok := list.([]any)
	if !ok || len(values) != 3 {
		t.Fatalf("flow list = %#v", list)
	}
	text := EditText(values)
	round, err := ParseValue(text)
	if err != nil {
		t.Fatal(err)
	}
	back, ok := round.([]any)
	if !ok || len(back) != 3 {
		t.Fatalf("round trip %q = %#v", text, round)
	}
}

func TestProjectSettingsAndFonts(t *testing.T) {
	d := &Document{Root: map[string]any{"project": map[string]any{}}}
	if err := d.SetProjectValue("jpeg_quality", 80); err != nil {
		t.Fatal(err)
	}
	if got := d.ProjectValue("jpeg_quality"); got != 80 {
		t.Fatalf("jpeg_quality = %v", got)
	}
	if err := d.SetProjectValue("auto_split", true); err != nil {
		t.Fatal(err)
	}
	if got := d.ProjectValue("auto_split"); got != true {
		t.Fatalf("auto_split = %v", got)
	}
	if err := d.AddFont(33, "assets/consola.ttf", 14, 16); err != nil {
		t.Fatal(err)
	}
	fonts, ok := d.Root["fonts"].([]any)
	if !ok || len(fonts) != 1 {
		t.Fatalf("fonts = %#v", d.Root["fonts"])
	}
}
