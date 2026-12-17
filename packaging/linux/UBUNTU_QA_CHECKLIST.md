# Ubuntu Desktop QA Checklist (Wave 15.4)

Reproducible manual verification checklist for OpenGrid Linux packages (`.deb` and `.flatpak`) across Ubuntu LTS releases, display servers, fractional scaling factors, clipboard interoperability, and Nautilus file association integration.

---

## 1. Test Matrix

Run the verification matrix across all combinations below (minimum target: **Ubuntu 22.04 LTS** and **Ubuntu 24.04 LTS**):

| Axis | Values to Verify |
|---|---|
| **OS** | Ubuntu 22.04 LTS (Jammy), Ubuntu 24.04 LTS (Noble) |
| **Session** | Wayland (`wayland`), X11 (`x11` / Ubuntu on Xorg) |
| **Scaling** | `100%`, `125%`, `150%`, `200%` |
| **Package** | `.deb` (`opengrid_<version>_amd64.deb`), `.flatpak` (`opengrid_<version>_linux_amd64.flatpak`) |

### Inspect Session Environment

Run before starting each session pass and record the output:

```bash
lsb_release -ds
echo "Session: $XDG_SESSION_TYPE | Desktop: $XDG_CURRENT_DESKTOP"
gsettings get org.gnome.mutter experimental-features
```

### Enable Fractional Scaling (if not already enabled)

- **Wayland**:
  ```bash
  gsettings set org.gnome.mutter experimental-features "['scale-monitor-framebuffer']"
  ```
- **X11**:
  ```bash
  gsettings set org.gnome.mutter experimental-features "['x11-randr-fractional-scaling']"
  ```
- Open **Settings → Displays**, select **125%**, **150%**, or **200%**, and apply before launching OpenGrid.

---

## 2. Package Installation & Desktop Integration

### 2.1 `.deb` Package

1. Install dependencies & `.deb` package:
   ```bash
   sudo apt-get update
   sudo apt-get install -y ./opengrid_<version>_amd64.deb
   ```
2. Verify installation metadata and files:
   ```bash
   dpkg -l opengrid
   which opengrid
   xdg-mime query default application/vnd.openxmlformats-officedocument.spreadsheetml.sheet
   ```
3. **Pass criteria**:
   - [ ] `opengrid` binary installed in `/usr/bin/opengrid` and launches cleanly from terminal and GNOME Application Grid.
   - [ ] Application icon (`opengrid.svg`) renders sharply in GNOME Dock and Application Grid.
   - [ ] Uninstalling via `sudo apt-get remove -y opengrid` succeeds cleanly.

### 2.2 `.flatpak` Bundle

1. Install Flathub remote and GNOME 47 runtime (once per machine), then install the bundle:
   ```bash
   flatpak remote-add --if-not-exists --user flathub https://dl.flathub.org/repo/flathub.flatpakrepo
   flatpak install -y --user ./opengrid_<version>_linux_amd64.flatpak
   ```
2. Launch from terminal and GNOME Application Grid:
   ```bash
   flatpak run io.github.mrevds.OpenGrid
   ```
3. **Pass criteria**:
   - [ ] App launches under `org.gnome.Platform//47` without WebKitGTK or sandbox permission errors.
   - [ ] Opening and saving files inside `~/Documents` works (`--filesystem=home`).
   - [ ] Uninstalling via `flatpak uninstall -y io.github.mrevds.OpenGrid` succeeds cleanly.

### 2.3 Nautilus File Associations (Double-Click Launch)

1. Prepare sample files in `~/Documents/opengrid-qa/`: `sample.xlsx`, `sample.xlsm`, `sample.ods`, `sample.csv`.
2. In **Nautilus (Files)**, right-click `sample.xlsx` → **Open With…** → select **OpenGrid** (and toggle **Always use for this file type** if testing default).
3. Double-click `sample.xlsx`, `sample.xlsm`, `sample.ods`, and `sample.csv`.
4. **Pass criteria**:
   - [ ] Double-clicking opens OpenGrid directly with the clicked file loaded (not an empty sheet).
   - [ ] Window title displays the filename and path; `StartupWMClass` groups the window under the OpenGrid dock icon.

---

## 3. Display Server & Fractional Scaling (`125%`, `150%`, `200%`)

Repeat for **Wayland** and **X11** at **125%**, **150%**, and **200%**:

1. Launch OpenGrid and load a workbook containing formulas, borders, merged cells, conditional formatting, and a chart.
2. Check rendering & pointer coordinate alignment:
   - [ ] Grid lines, headers (`A, B, C...` / `1, 2, 3...`), cell text, formula bar, and Ribbon icons are crisp (no double-blur or off-by-one pixel gaps).
   - [ ] Clicking any cell selects the exact cell under the cursor (test bottom-right cells as well as top-left).
   - [ ] Drag-selecting ranges, dragging column/row resize dividers, and dragging the fill handle track the cursor accurately.
   - [ ] Dragging and resizing an embedded SVG chart tracks the cursor accurately.
   - [ ] Resizing, maximizing, unmaximizing, and minimizing the window cause no black WebKitGTK surface or freeze.
   - [ ] Multi-monitor test (if available): dragging the window between `100%` and `150%`/`200%` monitors updates DPR cleanly.

---

## 4. Clipboard Interoperability (TSV + HTML)

Test with **LibreOffice Calc** (native desktop) and **Google Sheets** (Chromium and/or Firefox):

### Inspect Clipboard MIME Types (Optional Diagnostic)

- **Wayland**: `wl-paste --list-types`
- **X11**: `xclip -o -selection clipboard -t TARGETS`

Verify `text/plain` (TSV) and `text/html` are present after copying in OpenGrid.

### 4.1 OpenGrid → LibreOffice Calc

1. In OpenGrid, format a `4×4` range with bold header, background fill color, borders, currency number format (`$1,234.50`), and a `=SUM(...)` formula.
2. Press `Ctrl+C` in OpenGrid, switch to LibreOffice Calc, and press `Ctrl+V`.
3. **Pass criteria**:
   - [ ] All rows/columns land in the exact `4×4` grid structure (TSV fidelity).
   - [ ] Styling (font weight, fill color, borders) transfers via HTML clipboard.

### 4.2 LibreOffice Calc → OpenGrid

1. In LibreOffice Calc, create a `4×4` styled range (headers, numbers, dates, bold/colored cells), press `Ctrl+C`.
2. Switch to OpenGrid and press `Ctrl+V`.
3. **Pass criteria**:
   - [ ] Values and grid structure paste cleanly with no merged/collapsed columns.
   - [ ] Basic cell formatting (bold, background, text color) imports cleanly.

### 4.3 OpenGrid ↔ Google Sheets

1. Copy a `4×4` styled range from OpenGrid and paste (`Ctrl+V`) into Google Sheets in Chromium/Firefox.
2. Copy a `4×4` styled range from Google Sheets and paste (`Ctrl+V`) into OpenGrid.
3. **Pass criteria**:
   - [ ] Bidirectional copy/paste preserves grid alignment, numeric values, and basic HTML styling without extra blank rows or escaped quotes.

---

## 5. Core Functional Smoke Check

- [ ] Formula calculation (`=SUM(A1:A10)`, `=XLOOKUP(...)`, `=SORT(UNIQUE(...))`) updates immediately.
- [ ] Save `.xlsx` (`Ctrl+S`), close OpenGrid, reopen the saved `.xlsx` in OpenGrid and LibreOffice Calc — values, formulas, and styles match.
- [ ] File → Print / Export PDF completes without error.
- [ ] Check terminal / `journalctl --user -n 50` for any WebKitGTK or GTK warnings/segfaults.

---

## 6. `README.md` Results Recording Template

After completing a QA pass, copy and update the table below into `README.md`:

```markdown
### Linux Desktop Verification Matrix

| Ubuntu Version | Session | Scaling | Package | Nautilus `.xlsx` | Clipboard (Calc / Sheets) | Status | Tested Release |
|---|---|---|---|---|---|---|---|
| Ubuntu 22.04 LTS | Wayland | 100% / 125% / 150% / 200% | `.deb` | Pass | Pass | Pass | vX.Y.Z (YYYY-MM-DD) |
| Ubuntu 22.04 LTS | X11 | 100% / 125% / 150% / 200% | `.deb` | Pass | Pass | Pass | vX.Y.Z (YYYY-MM-DD) |
| Ubuntu 24.04 LTS | Wayland | 100% / 125% / 150% / 200% | `.deb` / `.flatpak` | Pass | Pass | Pass | vX.Y.Z (YYYY-MM-DD) |
| Ubuntu 24.04 LTS | X11 | 100% / 125% / 150% / 200% | `.deb` / `.flatpak` | Pass | Pass | Pass | vX.Y.Z (YYYY-MM-DD) |
```
