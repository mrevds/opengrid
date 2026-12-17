package settings

import (
	"bytes"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
)

var defaultExcelShortcuts = map[string]string{
	"autosum":     "Alt+=",
	"newSheet":    "Shift+F11",
	"autoFilter":  "Mod+Shift+L",
	"formatCells": "Mod+1",
	"toggleRef":   "F4",
	"calcNow":     "F9",
}

func cloneShortcuts(src map[string]string) map[string]string {
	if len(src) == 0 {
		return nil
	}
	dst := make(map[string]string, len(src))
	for k, v := range src {
		dst[k] = v
	}
	return dst
}

func sanitizeShortcuts(src map[string]string) map[string]string {
	if len(src) == 0 {
		return nil
	}
	dst := make(map[string]string, len(src))
	for k, v := range src {
		kk := strings.TrimSpace(k)
		vv := strings.TrimSpace(v)
		if kk != "" && vv != "" {
			dst[kk] = vv
		}
	}
	if len(dst) == 0 {
		return nil
	}
	return dst
}

// ApplyExcelLikePreset returns a copy of base configured for Excel-like mode,
// preserving user paths and limits while applying Excel defaults and shortcuts.
func ApplyExcelLikePreset(base Settings) Settings {
	out := base
	if len(base.CustomShortcuts) == 0 {
		out.CustomShortcuts = cloneShortcuts(defaultExcelShortcuts)
	} else {
		out.CustomShortcuts = cloneShortcuts(base.CustomShortcuts)
	}
	out.ExcelLikeMode = true
	out.KeymapPreset = KeymapExcel
	out.Palette = "emerald"
	out.FontFamily = "Calibri"
	out.FontSize = 11
	out.EnterMove = EnterDown
	out.ShowFormulaBar = true
	out.ShowGridlines = true
	out.ShowStatusBar = true
	out.FormulaAutocomplete = true
	return out
}

// ExportJSON returns normalized settings encoded as indented JSON.
func ExportJSON(s Settings) ([]byte, error) {
	norm := s.normalized()
	norm.CustomShortcuts = sanitizeShortcuts(norm.CustomShortcuts)
	raw, err := json.MarshalIndent(norm, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("settings export: %w", err)
	}
	return raw, nil
}

// ImportSettingsOrExcelProfile parses either native OpenGrid settings JSON,
// an Excel-style JSON profile, or an Excel-style XML options/shortcuts file,
// overlays it onto base, normalizes, and validates the result.
func ImportSettingsOrExcelProfile(data []byte, base Settings) (Settings, error) {
	trimmed := bytes.TrimSpace(data)
	trimmed = bytes.TrimPrefix(trimmed, []byte("\xef\xbb\xbf"))
	trimmed = bytes.TrimSpace(trimmed)
	if len(trimmed) == 0 {
		return Settings{}, errors.New("settings import: empty input")
	}

	out := base.normalized()
	out.CustomShortcuts = cloneShortcuts(out.CustomShortcuts)

	var err error
	if trimmed[0] == '<' {
		out, err = importXMLProfile(trimmed, out)
	} else {
		out, err = importJSONProfile(trimmed, out)
	}
	if err != nil {
		return Settings{}, err
	}

	out.UserName = strings.TrimSpace(out.UserName)
	out.FontFamily = strings.TrimSpace(out.FontFamily)
	out.DefaultFolder = strings.TrimSpace(out.DefaultFolder)
	if out.KeymapPreset == "" {
		out.KeymapPreset = KeymapDefault
	}
	out.CustomShortcuts = sanitizeShortcuts(out.CustomShortcuts)

	if err := out.Validate(); err != nil {
		return Settings{}, err
	}
	return out, nil
}

type excelProfileJSON struct {
	Calculation             *string           `json:"calculation"`
	ReferenceStyle          *string           `json:"referenceStyle"`
	MoveSelectionAfterEnter *string           `json:"moveSelectionAfterEnter"`
	MoveAfterEnter          *string           `json:"moveAfterEnter"`
	StandardFont            *string           `json:"standardFont"`
	StandardFontSize        *float32          `json:"standardFontSize"`
	Shortcuts               map[string]string `json:"shortcuts"`
}

func importJSONProfile(data []byte, out Settings) (Settings, error) {
	var rawMap map[string]json.RawMessage
	if err := json.Unmarshal(data, &rawMap); err != nil {
		return Settings{}, fmt.Errorf("settings import: invalid json: %w", err)
	}
	if rawMap == nil {
		return Settings{}, errors.New("settings import: expected json object")
	}

	if _, hasNativeShortcuts := rawMap["customShortcuts"]; hasNativeShortcuts {
		out.CustomShortcuts = nil
	}
	if err := json.Unmarshal(data, &out); err != nil {
		return Settings{}, fmt.Errorf("settings import: invalid json: %w", err)
	}

	var ep excelProfileJSON
	if err := json.Unmarshal(data, &ep); err != nil {
		return Settings{}, fmt.Errorf("settings import: invalid excel profile: %w", err)
	}
	if ep.Calculation != nil {
		if err := applyProfileOption(&out, "calculation", *ep.Calculation); err != nil {
			return Settings{}, err
		}
	}
	if ep.ReferenceStyle != nil {
		if err := applyProfileOption(&out, "referenceStyle", *ep.ReferenceStyle); err != nil {
			return Settings{}, err
		}
	}
	if ep.MoveSelectionAfterEnter != nil {
		if err := applyProfileOption(&out, "moveSelectionAfterEnter", *ep.MoveSelectionAfterEnter); err != nil {
			return Settings{}, err
		}
	} else if ep.MoveAfterEnter != nil {
		if err := applyProfileOption(&out, "moveAfterEnter", *ep.MoveAfterEnter); err != nil {
			return Settings{}, err
		}
	}
	if ep.StandardFont != nil {
		out.FontFamily = *ep.StandardFont
	}
	if ep.StandardFontSize != nil {
		out.FontSize = *ep.StandardFontSize
	}
	if len(ep.Shortcuts) > 0 {
		out.CustomShortcuts = mergeShortcuts(out.CustomShortcuts, ep.Shortcuts)
	}
	return out, nil
}

type xmlFrame struct {
	name            string
	text            strings.Builder
	hasChildElement bool
	optName         string
	shortcutAction  string
	hasShortcutKey  bool
}

func importXMLProfile(data []byte, out Settings) (Settings, error) {
	dec := xml.NewDecoder(bytes.NewReader(data))
	var stack []xmlFrame
	seenElement := false
	shortcuts := make(map[string]string)

	for {
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return Settings{}, fmt.Errorf("settings import: invalid xml: %w", err)
		}

		switch t := tok.(type) {
		case xml.StartElement:
			seenElement = true
			if len(stack) > 0 {
				stack[len(stack)-1].hasChildElement = true
			}
			frame := xmlFrame{name: strings.ToLower(t.Name.Local)}
			if err := handleXMLStartAttrs(&out, &frame, t.Attr, shortcuts); err != nil {
				return Settings{}, err
			}
			stack = append(stack, frame)
		case xml.CharData:
			if len(stack) > 0 && !stack[len(stack)-1].hasChildElement {
				stack[len(stack)-1].text.Write(t)
			}
		case xml.EndElement:
			if len(stack) == 0 {
				return Settings{}, errors.New("settings import: unexpected xml end element")
			}
			frame := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			txt := strings.TrimSpace(frame.text.String())
			if frame.name == "shortcut" || frame.name == "keybinding" {
				if !frame.hasShortcutKey {
					if frame.shortcutAction == "" || txt == "" {
						return Settings{}, fmt.Errorf("settings import: shortcut %q missing key", frame.shortcutAction)
					}
					shortcuts[frame.shortcutAction] = txt
				}
				continue
			}
			if frame.optName != "" && txt != "" {
				if err := applyProfileOption(&out, frame.optName, txt); err != nil {
					return Settings{}, err
				}
				continue
			}
			if !frame.hasChildElement && txt != "" && isKnownProfileOption(frame.name) {
				if err := applyProfileOption(&out, frame.name, txt); err != nil {
					return Settings{}, err
				}
			}
		}
	}

	if !seenElement {
		return Settings{}, errors.New("settings import: empty xml document")
	}
	if len(shortcuts) > 0 {
		out.CustomShortcuts = mergeShortcuts(out.CustomShortcuts, shortcuts)
	}
	return out, nil
}

func handleXMLStartAttrs(out *Settings, frame *xmlFrame, attrs []xml.Attr, shortcuts map[string]string) error {
	switch frame.name {
	case "shortcut", "keybinding":
		var action, key string
		for _, attr := range attrs {
			switch strings.ToLower(attr.Name.Local) {
			case "action", "command", "id":
				if action == "" {
					action = strings.TrimSpace(attr.Value)
				}
			case "key", "keys", "shortcut":
				if key == "" {
					key = strings.TrimSpace(attr.Value)
				}
			}
		}
		if action == "" {
			return errors.New("settings import: shortcut missing action")
		}
		if key != "" {
			shortcuts[action] = key
			frame.hasShortcutKey = true
		} else {
			frame.shortcutAction = action
		}
		return nil

	case "option", "setting", "property", "param":
		var optName, optVal string
		hasVal := false
		for _, attr := range attrs {
			switch strings.ToLower(attr.Name.Local) {
			case "name", "key":
				optName = strings.TrimSpace(attr.Value)
			case "value":
				optVal = attr.Value
				hasVal = true
			}
		}
		if optName != "" && hasVal && isKnownProfileOption(optName) {
			return applyProfileOption(out, optName, optVal)
		}
		frame.optName = optName
		return nil

	case "font":
		for _, attr := range attrs {
			switch strings.ToLower(attr.Name.Local) {
			case "family", "name":
				if err := applyProfileOption(out, "font", attr.Value); err != nil {
					return err
				}
			case "size":
				if err := applyProfileOption(out, "fontSize", attr.Value); err != nil {
					return err
				}
			}
		}
		return nil
	}

	for _, attr := range attrs {
		attrKey := strings.ToLower(attr.Name.Local)
		switch attrKey {
		case "value", "mode", "enabled", "style":
			if isKnownProfileOption(frame.name) {
				if err := applyProfileOption(out, frame.name, attr.Value); err != nil {
					return err
				}
			}
		default:
			if isKnownProfileOption(attrKey) {
				if err := applyProfileOption(out, attrKey, attr.Value); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func mergeShortcuts(base, extra map[string]string) map[string]string {
	dst := cloneShortcuts(base)
	if dst == nil {
		dst = make(map[string]string, len(extra))
	}
	for k, v := range extra {
		kk := strings.TrimSpace(k)
		vv := strings.TrimSpace(v)
		if kk != "" && vv != "" {
			dst[kk] = vv
		}
	}
	if len(dst) == 0 {
		return nil
	}
	return dst
}

func isKnownProfileOption(key string) bool {
	switch strings.ToLower(strings.TrimSpace(key)) {
	case "calculation", "calc", "calculationmode", "manualcalc",
		"referencestyle", "refstyle", "r1c1",
		"moveafterenter", "moveselectionafterenter", "entermove",
		"font", "fontfamily", "standardfont",
		"fontsize", "standardfontsize",
		"gridlines", "showgridlines",
		"formulabar", "showformulabar",
		"statusbar", "showstatusbar",
		"formulaautocomplete", "autocomplete",
		"excellikemode", "keymappreset", "theme", "palette",
		"username", "defaultzoom", "zoom",
		"iterative", "maxiterations", "maxchange",
		"newsheetcount", "autosave", "autosaveminutes",
		"recentlimit", "keepversions", "defaultfolder",
		"allowlocalpython":
		return true
	}
	return false
}

func applyProfileOption(out *Settings, key, val string) error {
	v := strings.TrimSpace(val)
	switch strings.ToLower(strings.TrimSpace(key)) {
	case "calculation", "calc", "calculationmode":
		switch strings.ToLower(v) {
		case "manual":
			out.ManualCalc = true
		case "automatic", "auto":
			out.ManualCalc = false
		default:
			return fmt.Errorf("settings import: invalid calculation mode %q", val)
		}
	case "manualcalc":
		b, err := parseImportBool(v)
		if err != nil {
			return err
		}
		out.ManualCalc = b
	case "referencestyle", "refstyle":
		switch strings.ToUpper(v) {
		case "R1C1":
			out.R1C1 = true
		case "A1":
			out.R1C1 = false
		default:
			return fmt.Errorf("settings import: invalid reference style %q", val)
		}
	case "r1c1":
		b, err := parseImportBool(v)
		if err != nil {
			return err
		}
		out.R1C1 = b
	case "moveafterenter", "moveselectionafterenter", "entermove":
		out.EnterMove = strings.ToLower(v)
	case "font", "fontfamily", "standardfont":
		out.FontFamily = v
	case "fontsize", "standardfontsize":
		f, err := strconv.ParseFloat(v, 32)
		if err != nil {
			return fmt.Errorf("settings import: invalid font size %q", val)
		}
		out.FontSize = float32(f)
	case "gridlines", "showgridlines":
		b, err := parseImportBool(v)
		if err != nil {
			return err
		}
		out.ShowGridlines = b
	case "formulabar", "showformulabar":
		b, err := parseImportBool(v)
		if err != nil {
			return err
		}
		out.ShowFormulaBar = b
	case "statusbar", "showstatusbar":
		b, err := parseImportBool(v)
		if err != nil {
			return err
		}
		out.ShowStatusBar = b
	case "formulaautocomplete", "autocomplete":
		b, err := parseImportBool(v)
		if err != nil {
			return err
		}
		out.FormulaAutocomplete = b
	case "excellikemode":
		b, err := parseImportBool(v)
		if err != nil {
			return err
		}
		out.ExcelLikeMode = b
	case "keymappreset":
		out.KeymapPreset = strings.ToLower(v)
	case "theme":
		out.Theme = strings.ToLower(v)
	case "palette":
		out.Palette = strings.ToLower(v)
	case "username":
		out.UserName = v
	case "defaultzoom", "zoom":
		n, err := strconv.Atoi(v)
		if err != nil {
			return fmt.Errorf("settings import: invalid zoom %q", val)
		}
		out.DefaultZoom = n
	case "iterative":
		b, err := parseImportBool(v)
		if err != nil {
			return err
		}
		out.Iterative = b
	case "maxiterations":
		n, err := strconv.Atoi(v)
		if err != nil {
			return fmt.Errorf("settings import: invalid maxIterations %q", val)
		}
		out.MaxIterations = n
	case "maxchange":
		f, err := strconv.ParseFloat(v, 64)
		if err != nil {
			return fmt.Errorf("settings import: invalid maxChange %q", val)
		}
		out.MaxChange = f
	case "newsheetcount":
		n, err := strconv.Atoi(v)
		if err != nil {
			return fmt.Errorf("settings import: invalid newSheetCount %q", val)
		}
		out.NewSheetCount = n
	case "autosave":
		b, err := parseImportBool(v)
		if err != nil {
			return err
		}
		out.AutoSave = b
	case "autosaveminutes":
		n, err := strconv.Atoi(v)
		if err != nil {
			return fmt.Errorf("settings import: invalid autoSaveMinutes %q", val)
		}
		out.AutoSaveMinutes = n
	case "recentlimit":
		n, err := strconv.Atoi(v)
		if err != nil {
			return fmt.Errorf("settings import: invalid recentLimit %q", val)
		}
		out.RecentLimit = n
	case "keepversions":
		n, err := strconv.Atoi(v)
		if err != nil {
			return fmt.Errorf("settings import: invalid keepVersions %q", val)
		}
		out.KeepVersions = n
	case "defaultfolder":
		out.DefaultFolder = v
	case "allowlocalpython":
		b, err := parseImportBool(v)
		if err != nil {
			return err
		}
		out.AllowLocalPython = b
	}
	return nil
}

func parseImportBool(val string) (bool, error) {
	switch strings.ToLower(strings.TrimSpace(val)) {
	case "yes", "on":
		return true, nil
	case "no", "off":
		return false, nil
	}
	b, err := strconv.ParseBool(strings.TrimSpace(val))
	if err != nil {
		return false, fmt.Errorf("settings import: invalid boolean %q", val)
	}
	return b, nil
}
