# dgus-tui

Terminal editor for DWIN DGUS II / T5L `project.yaml` files. It browses pages and
widgets, edits any widget field, renders a live preview with the same compiler that
builds the firmware, compiles `DWIN_SET`, flashes a panel over UART and keeps a small
live protocol panel next to the editor.

The compiler is [dwin-go](https://github.com/softovick/dwin-go); this project is only the
terminal user interface. No display server and no panel are needed to open, edit, preview
or build a project.

![dgus-tui editor](docs/screenshots/editor.png)

The header shows the editor version and the open project. Current version: **0.1.1**
(`dgus-tui --version`).

## Install and run

Requires Go 1.25+. The `dwin-go` module is fetched from GitHub at `v0.1.0`:

```sh
git clone https://github.com/softovick/dgus-tui
cd dgus-tui
go build -o dgus-tui .
```

Run a demo project from the companion repositories (clone them separately):

```sh
./dgus-tui --project ../dwin-go/demo/project.yaml
./dgus-tui --project ../dwin-python/demo/project.yaml
```

Without `--project`, `../dwin-go/demo/project.yaml` then `demo/project.yaml` is used when
present. `dgus-tui --help` prints the usage; `dgus-tui --version` prints the editor version.

## Layout

```
Pages │ Widgets │ Preview + Fields
```

* **Pages** lists the page id and its background image (`pages[].image` or
  `libraries.background`).
* **Widgets** lists display (`D`) and touch (`T`) controls of the selected page.
* **Preview** is the compiler's own `preview/pageN.png`, rendered as truecolor half blocks,
  with a pink rectangle around the selected widget.
* **Fields** is every YAML key of the selected widget. Enter on a field opens a one-line
  YAML editor; sequences such as `box: [x0, y0, x1, y1]` use flow syntax.

The footer lists the keys; the last line shows status, errors and prompts.

## Keys

| Key | Action |
|---|---|
| `Tab` / `Shift+Tab` | cycle panes |
| `↑`/`↓`, `j`/`k`, `PgUp`/`PgDn` | move in the focused pane |
| `Enter` | pages → widgets → fields; on a field, edit it |
| `a` / `A` | add a text / data display widget |
| `x` | delete page (Pages pane) or widget |
| `c` | duplicate page (Pages pane) or widget |
| `n` | add a page (prompts for an unused id 0..255) |
| `i` | set the page background (text prompt; the hint lists `libraries.background`) |
| `r` / `F5` | rebuild the preview now |
| `s` | save canonical YAML |
| `b` | build `out/DWIN_SET` |
| `d` | build and create the FAT32 `out/dwin.img` update image |
| `f` | flash over UART (prompts for the serial port) |
| `l` | open the live protocol panel |
| `p` | project settings: JPEG quality/icons/min, image limit, auto split |
| `g` | add a TTF font: path, then `id width height`; copied to `assets/` and added to `fonts:` |
| `q` | quit (asks again when there are unsaved changes) |

`p` opens project settings; the same JPEG quality, image limit and auto-split keys are
written under `project:`. `g` copies the TTF into `assets/`, adds a `fonts:` entry, and
`b` generates the binary library during the build.

Edits rebuild the preview after a 250 ms debounce. Changing any field, including `x`,
`y`, `box` and `area`, updates the compiler input.

## Preview

The editor marshals the in-memory document to a temporary YAML file **inside the project
directory**, so relative assets resolve exactly as for a real build, then calls
`adv.LoadProject` and `adv.WriteDWINSet` into a temporary output directory. It loads
`preview/page<N>.png` from that build. Nothing is left behind in the project tree.

A page without a background image cannot be previewed; the pane says so and `i` sets one.
The preview is a compiler render: runtime values, bars and curves keep their frames, and
text drawn with the panel's kernel font is not painted.

## Emulator

`--emulator` replaces the serial port with the in-memory `FakeDisplay` from `dwin-go`:

```sh
./dgus-tui --emulator --project ../dwin-go/demo/project.yaml
```

`f` runs the same upload path against the fake panel, and `l` then `c` connects the live
panel to it. Version `46/65/22`, the project resolution, page switching, VP reads/writes
and the curve demo work without hardware. The visual pane still shows the compiler
preview; this is a protocol emulator, not a pixel-accurate runtime.

## Build, flash, live

* `b` writes `out/DWIN_SET`, `out/lang.json`, `out/ui.json` and `out/preview/`. Compiler
  errors appear on the status line. `d` additionally creates a 64 MiB FAT32 `out/dwin.img`.
* `f` asks for a serial port, compiles the current in-memory document, and calls
  `adv.UploadWithProgress`. The upload guards with `WaitIdle`, freezes the GUI, writes the
  full display table, resets, waits for the panel and then writes the remaining slots.
  Progress is shown in the status bar. Building never flashes automatically.
* `l` opens the live panel: `c` connects, `x` disconnects, `←`/`→` switch pages, `v` reads a
  VP, `w` writes a VP, `d` pushes a two-channel curve demo, `r` refreshes the status and
  `l`/`Esc` closes the panel and disconnects. It shows CTP/GUI/OS versions, resolution,
  current page, VP `0x00AA` and the last eight `PollEvents` events.

Serial calls are serialized by one mutex per live session; polling and user actions never
run concurrently on the same `dwin.Display`.

## Limitations

* Saving writes canonical YAML: **comments are lost**. Unknown fields are preserved, but
  key order and formatting change.
* There is no undo. The editor keeps changes in memory until `s` or `q` confirmation.
* Preview needs a background image per page; the compiler cannot invent page art.
* Flash and live modes need real hardware and a serial port; the editor never probes ports
  on startup.
* The field editor accepts a single-line YAML value. Lists and maps must be written in flow
  style (`[1, 2, 3]`, `{a: 1}`).

## Related

* [dwin-go](https://github.com/softovick/dwin-go) — protocol, compiler, fonts, images,
  updates and demo.
* [dgus-studio](https://github.com/softovick/dgus-studio) — desktop editor for the same
  project format.

## License

MIT OR Apache-2.0. See [LICENSE-MIT](LICENSE-MIT) and [LICENSE-APACHE](LICENSE-APACHE).
Third-party notices are in [NOTICE.md](NOTICE.md).
