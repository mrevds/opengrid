package settings

import (
	"reflect"
	"strings"
	"testing"
)

func TestApplyExcelLikePreset(t *testing.T) {
	dir := t.TempDir()
	base := Defaults()
	base.UserName = "Alice"
	base.DefaultFolder = dir
	base.RecentLimit = 35
	base.KeepVersions = 90
	base.Theme = ThemeDark
	base.Palette = "copper"
	base.FontFamily = "Arial"
	base.FontSize = 14
	base.EnterMove = EnterRight
	base.ShowFormulaBar = false
	base.ShowGridlines = false
	base.ShowStatusBar = false
	base.FormulaAutocomplete = false

	got := ApplyExcelLikePreset(base)

	if got.UserName != "Alice" || got.DefaultFolder != dir || got.RecentLimit != 35 || got.KeepVersions != 90 || got.Theme != ThemeDark {
		t.Fatalf("user preferences were not preserved: %+v", got)
	}
	if !got.ExcelLikeMode || got.KeymapPreset != KeymapExcel || got.Palette != "emerald" ||
		got.FontFamily != "Calibri" || got.FontSize != 11 || got.EnterMove != EnterDown ||
		!got.ShowFormulaBar || !got.ShowGridlines || !got.ShowStatusBar || !got.FormulaAutocomplete {
		t.Fatalf("excel preset fields not applied: %+v", got)
	}
	wantShortcuts := map[string]string{
		"autosum":     "Alt+=",
		"newSheet":    "Shift+F11",
		"autoFilter":  "Mod+Shift+L",
		"formatCells": "Mod+1",
		"toggleRef":   "F4",
		"calcNow":     "F9",
	}
	if !reflect.DeepEqual(got.CustomShortcuts, wantShortcuts) {
		t.Fatalf("CustomShortcuts = %#v, want %#v", got.CustomShortcuts, wantShortcuts)
	}
	if err := got.Validate(); err != nil {
		t.Fatalf("Validate() failed: %v", err)
	}

	// Mutating returned map must not mutate defaults, and existing custom shortcuts must be preserved.
	got.CustomShortcuts["extra"] = "F10"
	second := ApplyExcelLikePreset(base)
	if _, exists := second.CustomShortcuts["extra"]; exists {
		t.Fatal("default shortcut map was mutated across calls")
	}

	base.CustomShortcuts = map[string]string{"customAction": "Ctrl+Shift+X"}
	preserved := ApplyExcelLikePreset(base)
	if !reflect.DeepEqual(preserved.CustomShortcuts, map[string]string{"customAction": "Ctrl+Shift+X"}) {
		t.Fatalf("existing CustomShortcuts = %#v, want preserved", preserved.CustomShortcuts)
	}
	preserved.CustomShortcuts["customAction"] = "F2"
	if base.CustomShortcuts["customAction"] != "Ctrl+Shift+X" {
		t.Fatal("mutating preset result mutated base.CustomShortcuts")
	}
}

func TestExportAndImportNativeSettingsJSON(t *testing.T) {
	dir := t.TempDir()
	in := Defaults()
	in.UserName = "  Bob  "
	in.Theme = ThemeDark
	in.Palette = "teal"
	in.FontFamily = "Verdana"
	in.FontSize = 12
	in.ManualCalc = true
	in.R1C1 = true
	in.EnterMove = EnterRight
	in.ExcelLikeMode = true
	in.KeymapPreset = KeymapExcel
	in.DefaultFolder = dir
	in.CustomShortcuts = map[string]string{
		"autosum": "Alt+=",
		"calcNow": "F9",
	}

	raw, err := ExportJSON(in)
	if err != nil {
		t.Fatalf("ExportJSON: %v", err)
	}
	if !strings.Contains(string(raw), "\n  \"") {
		t.Fatalf("expected indented JSON, got:\n%s", string(raw))
	}

	got, err := ImportSettingsOrExcelProfile(raw, Defaults())
	if err != nil {
		t.Fatalf("ImportSettingsOrExcelProfile: %v", err)
	}
	want := in.normalized()
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("round-trip mismatch:\ngot:  %+v\nwant: %+v", got, want)
	}

	// Partial native JSON preserves unspecified fields from base, and replaces customShortcuts if present.
	base := Defaults()
	base.UserName = "BaseUser"
	base.CustomShortcuts = map[string]string{"old": "F1"}
	partial := `{"theme":"dark","customShortcuts":{"new":"F2"}}`
	gotPartial, err := ImportSettingsOrExcelProfile([]byte(partial), base)
	if err != nil {
		t.Fatalf("partial native import: %v", err)
	}
	if gotPartial.UserName != "BaseUser" || gotPartial.Theme != ThemeDark {
		t.Fatalf("unexpected partial result: %+v", gotPartial)
	}
	if !reflect.DeepEqual(gotPartial.CustomShortcuts, map[string]string{"new": "F2"}) {
		t.Fatalf("CustomShortcuts = %#v, want only new", gotPartial.CustomShortcuts)
	}
}

func TestImportExcelProfileJSON(t *testing.T) {
	base := Defaults()
	base.UserName = "Analyst"
	base.RecentLimit = 42

	payload := `{
		"calculation": "manual",
		"referenceStyle": "R1C1",
		"moveSelectionAfterEnter": "right",
		"standardFont": "Arial",
		"standardFontSize": 12.5,
		"showGridlines": false,
		"showFormulaBar": false,
		"shortcuts": {
			"autosum": "Alt+=",
			"toggleRef": "F4"
		}
	}`
	got, err := ImportSettingsOrExcelProfile([]byte(payload), base)
	if err != nil {
		t.Fatalf("ImportSettingsOrExcelProfile: %v", err)
	}
	if got.UserName != "Analyst" || got.RecentLimit != 42 {
		t.Fatalf("base fields lost: %+v", got)
	}
	if !got.ManualCalc || !got.R1C1 || got.EnterMove != EnterRight ||
		got.FontFamily != "Arial" || got.FontSize != 12.5 ||
		got.ShowGridlines || got.ShowFormulaBar {
		t.Fatalf("excel profile JSON not applied: %+v", got)
	}
	wantShortcuts := map[string]string{"autosum": "Alt+=", "toggleRef": "F4"}
	if !reflect.DeepEqual(got.CustomShortcuts, wantShortcuts) {
		t.Fatalf("CustomShortcuts = %#v, want %#v", got.CustomShortcuts, wantShortcuts)
	}

	// Automatic + A1 flips boolean flags back off.
	resetPayload := `{"calculation":"automatic","referenceStyle":"A1","moveSelectionAfterEnter":"none"}`
	resetGot, err := ImportSettingsOrExcelProfile([]byte(resetPayload), got)
	if err != nil {
		t.Fatalf("reset import: %v", err)
	}
	if resetGot.ManualCalc || resetGot.R1C1 || resetGot.EnterMove != EnterNone {
		t.Fatalf("reset fields not applied: %+v", resetGot)
	}
}

func TestImportExcelProfileXML(t *testing.T) {
	base := Defaults()
	base.UserName = "ExcelUser"

	// Attribute-based .exportedUI-style XML with UTF-8 BOM and leading whitespace.
	xmlAttr := "\xef\xbb\xbf  \n" + `<mso:customUI xmlns:mso="http://schemas.microsoft.com/office/2009/07/customui">
  <options calculation="manual" referenceStyle="R1C1" moveAfterEnter="right" font="Segoe UI" fontSize="10.5" gridlines="false" formulaBar="false"/>
  <shortcuts>
    <shortcut action="autosum" key="Alt+="/>
    <shortcut action="toggleRef" key="F4"/>
  </shortcuts>
</mso:customUI>`
	gotAttr, err := ImportSettingsOrExcelProfile([]byte(xmlAttr), base)
	if err != nil {
		t.Fatalf("attribute XML import: %v", err)
	}
	if gotAttr.UserName != "ExcelUser" || !gotAttr.ManualCalc || !gotAttr.R1C1 ||
		gotAttr.EnterMove != EnterRight || gotAttr.FontFamily != "Segoe UI" ||
		gotAttr.FontSize != 10.5 || gotAttr.ShowGridlines || gotAttr.ShowFormulaBar {
		t.Fatalf("attribute XML settings mismatch: %+v", gotAttr)
	}
	wantShortcuts := map[string]string{"autosum": "Alt+=", "toggleRef": "F4"}
	if !reflect.DeepEqual(gotAttr.CustomShortcuts, wantShortcuts) {
		t.Fatalf("attribute XML shortcuts = %#v, want %#v", gotAttr.CustomShortcuts, wantShortcuts)
	}

	// Element-based XML + <option> + <font> tags.
	xmlElems := `<?xml version="1.0" encoding="UTF-8"?>
<settings>
  <calculation>automatic</calculation>
  <referenceStyle>A1</referenceStyle>
  <moveAfterEnter>up</moveAfterEnter>
  <font family="Verdana" size="13"/>
  <option name="gridlines" value="true"/>
  <option name="formulaBar" value="true"/>
  <shortcut action="calcNow">F9</shortcut>
</settings>`
	gotElems, err := ImportSettingsOrExcelProfile([]byte(xmlElems), gotAttr)
	if err != nil {
		t.Fatalf("element XML import: %v", err)
	}
	if gotElems.ManualCalc || gotElems.R1C1 || gotElems.EnterMove != EnterUp ||
		gotElems.FontFamily != "Verdana" || gotElems.FontSize != 13 ||
		!gotElems.ShowGridlines || !gotElems.ShowFormulaBar {
		t.Fatalf("element XML settings mismatch: %+v", gotElems)
	}
	if gotElems.CustomShortcuts["calcNow"] != "F9" || gotElems.CustomShortcuts["autosum"] != "Alt+=" {
		t.Fatalf("element XML shortcuts = %#v", gotElems.CustomShortcuts)
	}
}

func TestImportMalformedErrors(t *testing.T) {
	cases := []struct {
		name    string
		payload string
	}{
		{name: "empty", payload: ""},
		{name: "whitespace", payload: "   \t\n  "},
		{name: "truncated json", payload: "{"},
		{name: "json array", payload: "[]"},
		{name: "json null", payload: "null"},
		{name: "json string", payload: `"hello"`},
		{name: "json wrong field type", payload: `{"fontSize":"big"}`},
		{name: "json invalid calculation", payload: `{"calculation":"bogus"}`},
		{name: "json invalid referenceStyle", payload: `{"referenceStyle":"Z9"}`},
		{name: "json invalid enter direction", payload: `{"moveSelectionAfterEnter":"diagonal"}`},
		{name: "json out of range fontSize", payload: `{"fontSize":999}`},
		{name: "json unknown theme", payload: `{"theme":"pink"}`},
		{name: "json unknown palette", payload: `{"palette":"neon"}`},
		{name: "json zero sheets", payload: `{"newSheetCount":0}`},
		{name: "xml unclosed tag", payload: `<settings><calculation>manual`},
		{name: "xml mismatched tag", payload: `<settings><calculation>manual</settings>`},
		{name: "xml prolog only", payload: `<?xml version="1.0"?>`},
		{name: "xml shortcut missing action", payload: `<settings><shortcut key="F4"/></settings>`},
		{name: "xml shortcut missing key", payload: `<settings><shortcut action="autosum"/></settings>`},
		{name: "xml invalid calculation", payload: `<settings calculation="bogus"/>`},
		{name: "xml invalid fontSize", payload: `<settings fontSize="abc"/>`},
		{name: "xml invalid bool", payload: `<settings gridlines="maybe"/>`},
		{name: "xml out of range zoom", payload: `<settings defaultZoom="999"/>`},
	}

	base := Defaults()
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := ImportSettingsOrExcelProfile([]byte(tc.payload), base)
			if err == nil {
				t.Fatalf("expected error for %s (%q), got nil", tc.name, tc.payload)
			}
		})
	}
}
