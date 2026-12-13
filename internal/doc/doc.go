// Package doc edits a DGUS project YAML as a generic tree. Every key that the
// compiler does not know about survives a load/save cycle; comments do not.
package doc

import (
	"bytes"
	"fmt"
	"os"
	"sort"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

// Document is a project YAML file held as a generic tree.
type Document struct {
	Path string
	Root map[string]any
}

// New returns a minimal editable project. It is not written until Save.
func New(path string) *Document {
	return &Document{
		Path: path,
		Root: map[string]any{
			"project": map[string]any{
				"name":           "untitled",
				"version":        1,
				"screen":         map[string]any{"width": 480, "height": 320},
				"direction":      0,
				"background_icl": 32,
			},
			"pages": []any{
				map[string]any{"id": 0, "display": []any{}, "touch": []any{}},
			},
		},
	}
}

// Load reads path into a Document.
func Load(path string) (*Document, error) {
	blob, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var root map[string]any
	if err := yaml.Unmarshal(blob, &root); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if root == nil {
		root = map[string]any{}
	}
	normalized, _ := normalize(root).(map[string]any)
	return &Document{Path: path, Root: normalized}, nil
}

// normalize converts the map[any]any nodes yaml.v3 creates for nested mappings
// into map[string]any, so every widget and library entry has string keys.
func normalize(v any) any {
	switch t := v.(type) {
	case map[string]any:
		for key, value := range t {
			t[key] = normalize(value)
		}
		return t
	case map[any]any:
		m := make(map[string]any, len(t))
		for key, value := range t {
			m[fmt.Sprint(key)] = normalize(value)
		}
		return m
	case []any:
		for i := range t {
			t[i] = normalize(t[i])
		}
		return t
	}
	return v
}

// Marshal renders the tree as canonical YAML. Comments are lost by design.
func (d *Document) Marshal() ([]byte, error) {
	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(forMarshal(d.Root)); err != nil {
		return nil, err
	}
	if err := enc.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// forMarshal writes canonical numeric keys (variables, library slots) as YAML ints:
// a quoted "0" key does not decode back into the compiler's map[int]string fields.
func forMarshal(v any) any {
	switch t := v.(type) {
	case map[string]any:
		m := make(map[any]any, len(t))
		for key, value := range t {
			var out any = key
			if n, err := strconv.Atoi(key); err == nil && strconv.Itoa(n) == key {
				out = n
			}
			m[out] = forMarshal(value)
		}
		return m
	case []any:
		list := make([]any, len(t))
		for i := range t {
			list[i] = forMarshal(t[i])
		}
		return list
	}
	return v
}

// Save writes the canonical YAML to path and remembers it as the document path.
func (d *Document) Save(path string) error {
	blob, err := d.Marshal()
	if err != nil {
		return err
	}
	if err := os.WriteFile(path, blob, 0o644); err != nil {
		return err
	}
	d.Path = path
	return nil
}

// Name returns project.name or the file name.
func (d *Document) Name() string {
	if p, ok := d.Root["project"].(map[string]any); ok {
		if name, ok := p["name"].(string); ok && name != "" {
			return name
		}
	}
	return d.Path
}

// ProjectVersion returns the project's firmware version field, if present.
func (d *Document) ProjectVersion() string {
	p, err := d.Project(false)
	if err != nil {
		return ""
	}
	switch v := p["version"].(type) {
	case int:
		return fmt.Sprint(v)
	case int64:
		return fmt.Sprint(v)
	case uint64:
		return fmt.Sprint(v)
	case float64:
		return fmt.Sprint(int(v))
	case string:
		return v
	}
	return ""
}

// Project returns the `project:` map, creating it when create is true.
func (d *Document) Project(create bool) (map[string]any, error) {
	raw, ok := d.Root["project"]
	if !ok || raw == nil {
		if !create {
			return nil, fmt.Errorf("project: missing")
		}
		m := map[string]any{}
		d.Root["project"] = m
		return m, nil
	}
	m, ok := raw.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("project: expected a mapping")
	}
	return m, nil
}

// ProjectValue returns a top-level `project:` setting.
func (d *Document) ProjectValue(key string) any {
	p, err := d.Project(false)
	if err != nil {
		return nil
	}
	return p[key]
}

// SetProjectValue writes a top-level `project:` setting.
func (d *Document) SetProjectValue(key string, value any) error {
	p, err := d.Project(true)
	if err != nil {
		return err
	}
	p[key] = value
	return nil
}

// AddFont adds or replaces a `fonts:` entry. A TTF entry is rasterised by the compiler.
func (d *Document) AddFont(id int, ttf string, width, height int) error {
	if id < 0 || id > 255 {
		return fmt.Errorf("font id must be 0..255")
	}
	raw, ok := d.Root["fonts"]
	if !ok || raw == nil {
		raw = []any{}
	}
	list, ok := raw.([]any)
	if !ok {
		return fmt.Errorf("fonts: expected a sequence")
	}
	entry := map[string]any{"id": id, "ttf": ttf, "width": width, "height": height}
	replaced := false
	for i, item := range list {
		m, ok := item.(map[string]any)
		if !ok {
			continue
		}
		if n, ok := toInt(m["id"]); ok && n == id {
			list[i] = entry
			replaced = true
			break
		}
	}
	if !replaced {
		list = append(list, entry)
	}
	d.Root["fonts"] = list
	return nil
}

// Screen returns the project screen size, falling back to the compiler default.// Screen returns the project screen size, falling back to the compiler default.
func (d *Document) Screen() (int, int) {
	w, h := 320, 480
	if p, err := d.Project(false); err == nil {
		if screen, ok := p["screen"].(map[string]any); ok {
			if n, ok := toInt(screen["width"]); ok && n > 0 {
				w = n
			}
			if n, ok := toInt(screen["height"]); ok && n > 0 {
				h = n
			}
		}
	}
	return w, h
}

// PageImage returns the page's own background image, if any.
func (d *Document) PageImage(page int) string {
	p, err := d.Page(page)
	if err != nil {
		return ""
	}
	s, _ := p["image"].(string)
	return s
}

// Backgrounds returns libraries.background as ICL slot -> path.
func (d *Document) Backgrounds() map[int]string {
	out := map[int]string{}
	libs, ok := d.Root["libraries"].(map[string]any)
	if !ok {
		return out
	}
	bg, ok := libs["background"].(map[string]any)
	if !ok {
		return out
	}
	for key, value := range bg {
		path, ok := value.(string)
		if !ok {
			continue
		}
		id, err := strconv.Atoi(key)
		if err != nil {
			continue
		}
		out[id] = path
	}
	return out
}

// PageICLs maps a page id to the background library that carries it, mirroring the
// compiler's split rule. shortcut: auto_split is resolved only at build time, so a
// live page switch keeps the primary library until the project is built.
func (d *Document) PageICLs() map[int]int {
	primary, secondary, split := 32, 0, 0
	if p, err := d.Project(false); err == nil {
		if n, ok := toInt(p["background_icl"]); ok && n > 0 {
			primary = n
		}
		if n, ok := toInt(p["background_icl2"]); ok {
			secondary = n
		}
		if n, ok := toInt(p["background_split"]); ok {
			split = n
		}
	}
	out := map[int]int{}
	list, err := d.pageList(false)
	if err != nil {
		return out
	}
	for _, raw := range list {
		m, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		id, ok := toInt(m["id"])
		if !ok {
			continue
		}
		out[id] = primary
		if secondary != 0 && split != 0 && id >= split {
			out[id] = secondary
		}
	}
	return out
}

// PageCount is the number of pages.
func (d *Document) PageCount() int {
	list, err := d.pageList(false)
	if err != nil {
		return 0
	}
	return len(list)
}

// Page returns page i.
func (d *Document) Page(i int) (map[string]any, error) {
	list, err := d.pageList(false)
	if err != nil {
		return nil, err
	}
	if i < 0 || i >= len(list) {
		return nil, fmt.Errorf("page index %d out of range", i)
	}
	m, ok := list[i].(map[string]any)
	if !ok {
		return nil, fmt.Errorf("page %d: expected a mapping", i)
	}
	return m, nil
}

// NextPageID returns the first free page id above the highest current one.
func (d *Document) NextPageID() int {
	max := -1
	list, err := d.pageList(false)
	if err != nil {
		return 0
	}
	for _, raw := range list {
		if m, ok := raw.(map[string]any); ok {
			if id, ok := toInt(m["id"]); ok && id > max {
				max = id
			}
		}
	}
	return max + 1
}

// AddPage appends an empty page and returns its index.
func (d *Document) AddPage(id int) (int, error) {
	if id < 0 || id > 255 {
		return 0, fmt.Errorf("page id %d out of range 0..255", id)
	}
	list, err := d.pageList(true)
	if err != nil {
		return 0, err
	}
	for _, raw := range list {
		if m, ok := raw.(map[string]any); ok {
			if n, ok := toInt(m["id"]); ok && n == id {
				return 0, fmt.Errorf("page id %d already exists", id)
			}
		}
	}
	list = append(list, map[string]any{
		"id":      id,
		"display": []any{},
		"touch":   []any{},
	})
	d.Root["pages"] = list
	return len(list) - 1, nil
}

// DuplicatePage deep-copies page i under a new id and returns its index.
func (d *Document) DuplicatePage(i int) (int, error) {
	p, err := d.Page(i)
	if err != nil {
		return 0, err
	}
	list, err := d.pageList(false)
	if err != nil {
		return 0, err
	}
	copyMap, _ := cloneValue(p).(map[string]any)
	id := d.NextPageID()
	if id > 255 {
		return 0, fmt.Errorf("no free page id below 256")
	}
	copyMap["id"] = id
	// A page that takes its background from libraries.background would lose it under
	// the new id, so pin the image on the copy.
	if _, ok := copyMap["image"]; !ok {
		if oldID, ok := toInt(p["id"]); ok {
			if path := d.Backgrounds()[oldID]; path != "" {
				copyMap["image"] = path
			}
		}
	}
	list = append(list, copyMap)
	d.Root["pages"] = list
	return len(list) - 1, nil
}

// RemovePage deletes page i.
func (d *Document) RemovePage(i int) error {
	list, err := d.pageList(false)
	if err != nil {
		return err
	}
	if i < 0 || i >= len(list) {
		return fmt.Errorf("page index %d out of range", i)
	}
	if len(list) == 1 {
		return fmt.Errorf("cannot delete the last page")
	}
	list = append(list[:i], list[i+1:]...)
	d.Root["pages"] = list
	return nil
}

// SetPageImage sets pages[i].image; an empty path removes the key.
func (d *Document) SetPageImage(i int, path string) error {
	p, err := d.Page(i)
	if err != nil {
		return err
	}
	if path == "" {
		delete(p, "image")
		return nil
	}
	p["image"] = path
	return nil
}

// Widget is one display or touch entry of a page.
type Widget struct {
	Kind  string // "display" or "touch"
	Index int
	Data  map[string]any
}

// Widgets lists the display widgets followed by the touch widgets of page i.
func (d *Document) Widgets(i int) ([]Widget, error) {
	p, err := d.Page(i)
	if err != nil {
		return nil, err
	}
	var out []Widget
	for _, kind := range []string{"display", "touch"} {
		raw, _ := p[kind].([]any)
		for index, v := range raw {
			if m, ok := v.(map[string]any); ok {
				out = append(out, Widget{Kind: kind, Index: index, Data: m})
			}
		}
	}
	return out, nil
}

// AddWidget appends w to page i's kind list and returns it.
func (d *Document) AddWidget(i int, kind string, w map[string]any) (Widget, error) {
	list, err := d.widgetList(i, kind, true)
	if err != nil {
		return Widget{}, err
	}
	list = append(list, w)
	if err := d.setWidgetList(i, kind, list); err != nil {
		return Widget{}, err
	}
	return Widget{Kind: kind, Index: len(list) - 1, Data: w}, nil
}

// RemoveWidget deletes entry index from page i's kind list.
func (d *Document) RemoveWidget(i int, kind string, index int) error {
	list, err := d.widgetList(i, kind, false)
	if err != nil {
		return err
	}
	if index < 0 || index >= len(list) {
		return fmt.Errorf("%s widget index %d out of range", kind, index)
	}
	list = append(list[:index], list[index+1:]...)
	return d.setWidgetList(i, kind, list)
}

// DuplicateWidget copies entry index of page i's kind list and returns the copy.
func (d *Document) DuplicateWidget(i int, kind string, index int) (Widget, error) {
	list, err := d.widgetList(i, kind, false)
	if err != nil {
		return Widget{}, err
	}
	if index < 0 || index >= len(list) {
		return Widget{}, fmt.Errorf("%s widget index %d out of range", kind, index)
	}
	m, ok := list[index].(map[string]any)
	if !ok {
		return Widget{}, fmt.Errorf("%s widget %d: expected a mapping", kind, index)
	}
	copyMap, _ := cloneValue(m).(map[string]any)
	list = append(list, copyMap)
	if err := d.setWidgetList(i, kind, list); err != nil {
		return Widget{}, err
	}
	return Widget{Kind: kind, Index: len(list) - 1, Data: copyMap}, nil
}

// SetWidgetField assigns one YAML field of a widget.
func (d *Document) SetWidgetField(page int, kind string, index int, key string, value any) error {
	list, err := d.widgetList(page, kind, false)
	if err != nil {
		return err
	}
	if index < 0 || index >= len(list) {
		return fmt.Errorf("%s widget index %d out of range", kind, index)
	}
	m, ok := list[index].(map[string]any)
	if !ok {
		return fmt.Errorf("%s widget %d: expected a mapping", kind, index)
	}
	if key == "" {
		return fmt.Errorf("empty field name")
	}
	m[key] = value
	return nil
}

// Field is one key/value pair of a widget, sorted by key.
type Field struct {
	Key   string
	Value any
}

// Fields lists a widget's fields in key order.
func Fields(m map[string]any) []Field {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := make([]Field, 0, len(keys))
	for _, k := range keys {
		out = append(out, Field{Key: k, Value: m[k]})
	}
	return out
}

// Compact renders a value on one line for the inspector.
func Compact(v any) string {
	switch t := v.(type) {
	case nil:
		return "null"
	case string:
		return t
	case []any:
		parts := make([]string, len(t))
		for i := range t {
			parts[i] = Compact(t[i])
		}
		return "[" + strings.Join(parts, ", ") + "]"
	case map[string]any:
		fields := Fields(t)
		parts := make([]string, len(fields))
		for i, f := range fields {
			parts[i] = f.Key + ": " + Compact(f.Value)
		}
		return "{" + strings.Join(parts, ", ") + "}"
	default:
		blob, err := yaml.Marshal(v)
		if err != nil {
			return fmt.Sprint(v)
		}
		return strings.TrimSpace(string(blob))
	}
}

// EditText renders a value for the one-line field editor. Strings are quoted only
// when plain YAML would read them as something else (a comment, a number, a bool).
func EditText(v any) string {
	switch t := v.(type) {
	case nil:
		return "null"
	case string:
		if t == "" {
			return `""`
		}
		blob, err := yaml.Marshal(t)
		if err == nil {
			return strings.TrimSpace(string(blob))
		}
		return strconv.Quote(t)
	case []any:
		parts := make([]string, len(t))
		for i := range t {
			parts[i] = flow(t[i])
		}
		return "[" + strings.Join(parts, ", ") + "]"
	case map[string]any:
		fields := Fields(t)
		parts := make([]string, len(fields))
		for i, f := range fields {
			parts[i] = strconv.Quote(f.Key) + ": " + flow(f.Value)
		}
		return "{" + strings.Join(parts, ", ") + "}"
	default:
		blob, err := yaml.Marshal(v)
		if err != nil {
			return fmt.Sprint(v)
		}
		return strings.TrimSpace(string(blob))
	}
}

// ParseValue reads one YAML value. A plain input that YAML would read as a comment
// (a bare colour such as #ffffff) is taken literally as a string.
func ParseValue(s string) (any, error) {
	var v any
	if err := yaml.Unmarshal([]byte(s), &v); err != nil {
		return nil, err
	}
	if v == nil && strings.TrimSpace(s) != "" {
		switch strings.ToLower(strings.TrimSpace(s)) {
		case "null", "~":
		default:
			return strings.TrimSpace(s), nil
		}
	}
	return v, nil
}

func flow(v any) string {
	switch t := v.(type) {
	case nil:
		return "null"
	case string:
		return strconv.Quote(t)
	case []any:
		parts := make([]string, len(t))
		for i := range t {
			parts[i] = flow(t[i])
		}
		return "[" + strings.Join(parts, ", ") + "]"
	case map[string]any:
		fields := Fields(t)
		parts := make([]string, len(fields))
		for i, f := range fields {
			parts[i] = strconv.Quote(f.Key) + ": " + flow(f.Value)
		}
		return "{" + strings.Join(parts, ", ") + "}"
	default:
		blob, err := yaml.Marshal(v)
		if err != nil {
			return fmt.Sprint(v)
		}
		return strings.TrimSpace(string(blob))
	}
}

func (d *Document) pageList(create bool) ([]any, error) {
	raw, ok := d.Root["pages"]
	if !ok || raw == nil {
		if !create {
			return nil, fmt.Errorf("pages: missing")
		}
		list := []any{}
		d.Root["pages"] = list
		return list, nil
	}
	list, ok := raw.([]any)
	if !ok {
		return nil, fmt.Errorf("pages: expected a list")
	}
	return list, nil
}

func (d *Document) widgetList(page int, kind string, create bool) ([]any, error) {
	p, err := d.Page(page)
	if err != nil {
		return nil, err
	}
	if kind != "display" && kind != "touch" {
		return nil, fmt.Errorf("unknown widget kind %q", kind)
	}
	raw, ok := p[kind]
	if !ok || raw == nil {
		if !create {
			return nil, fmt.Errorf("%s: missing", kind)
		}
		list := []any{}
		p[kind] = list
		return list, nil
	}
	list, ok := raw.([]any)
	if !ok {
		return nil, fmt.Errorf("%s: expected a list", kind)
	}
	return list, nil
}

func (d *Document) setWidgetList(page int, kind string, list []any) error {
	p, err := d.Page(page)
	if err != nil {
		return err
	}
	p[kind] = list
	return nil
}

func toInt(v any) (int, bool) {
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

func cloneValue(v any) any {
	switch t := v.(type) {
	case map[string]any:
		m := make(map[string]any, len(t))
		for k, value := range t {
			m[k] = cloneValue(value)
		}
		return m
	case []any:
		list := make([]any, len(t))
		for i := range t {
			list[i] = cloneValue(t[i])
		}
		return list
	default:
		return v
	}
}
