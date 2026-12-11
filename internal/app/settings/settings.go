// Package settings stores user preferences in settings.json inside the OS config directory.
package settings

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"opengrid/internal/platform"
)

const fileName = "settings.json"

// Enter key directions after committing a cell.
const (
	EnterDown  = "down"
	EnterRight = "right"
	EnterUp    = "up"
	EnterLeft  = "left"
	EnterNone  = "none"
)

// Interface themes.
const (
	ThemeLight  = "light"
	ThemeDark   = "dark"
	ThemeSystem = "system"
)

// Number display locales.
const (
	LocaleEN = "en"
	LocaleRU = "ru"
)

// Palettes are the accent colours defined in the frontend stylesheet.
var Palettes = []string{"copper", "emerald", "teal", "cobalt", "graphite"}

// Limits for user-entered values.
const (
	MaxUserNameLen  = 64
	MaxNewSheets    = 255
	MinFontSize     = 6
	MaxFontSize     = 72
	MaxIterations   = 32767
	MinZoom         = 50
	MaxZoom         = 200
	MinAutoSaveMins = 1
	MaxAutoSaveMins = 60
	MaxRecentFiles  = 50
	MaxVersions     = 200
)

// Settings are the user preferences shown in File → Settings.
type Settings struct {
	// General.
	UserName      string  `json:"userName"` // author of comments and saved .xlsx files
	Theme         string  `json:"theme"`
	Palette       string  `json:"palette"`
	FontFamily    string  `json:"fontFamily"` // default font of new workbooks
	FontSize      float32 `json:"fontSize"`
	NewSheetCount int     `json:"newSheetCount"`

	// Formulas.
	ManualCalc          bool    `json:"manualCalc"`
	Iterative           bool    `json:"iterative"`
	MaxIterations       int     `json:"maxIterations"`
	MaxChange           float64 `json:"maxChange"`
	FormulaAutocomplete bool    `json:"formulaAutocomplete"`

	// Editing.
	EnterMove string `json:"enterMove"`
	// NumberLocale is how numbers and dates are shown: "en" (1,234.56) or "ru" (1 234,56).
	NumberLocale string `json:"numberLocale"`

	// View.
	ShowFormulaBar bool `json:"showFormulaBar"`
	ShowStatusBar  bool `json:"showStatusBar"`
	ShowGridlines  bool `json:"showGridlines"`
	DefaultZoom    int  `json:"defaultZoom"` // percent

	// Saving.
	AutoSave        bool `json:"autoSave"`
	AutoSaveMinutes int  `json:"autoSaveMinutes"`
	// TourDone is set once the first-run tour was finished or skipped.
	TourDone bool `json:"tourDone"`
	// KeepVersions is how many saved versions of each file to keep (0 = no history).
	KeepVersions  int    `json:"keepVersions"`
	DefaultFolder string `json:"defaultFolder"` // start folder of Open/Save dialogs
	RecentLimit   int    `json:"recentLimit"`   // files listed on the File page
}

// Defaults returns the settings used before the user changes anything (Excel's defaults where they exist).
func Defaults() Settings {
	return Settings{
		Theme:               ThemeLight,
		Palette:             "copper",
		FontFamily:          "Calibri",
		FontSize:            11,
		NewSheetCount:       1,
		MaxIterations:       100,
		MaxChange:           0.001,
		FormulaAutocomplete: true,
		EnterMove:           EnterDown,
		NumberLocale:        LocaleEN,
		ShowFormulaBar:      true,
		ShowStatusBar:       true,
		ShowGridlines:       true,
		DefaultZoom:         100,
		AutoSave:            true,
		AutoSaveMinutes:     1,
		RecentLimit:         20,
		KeepVersions:        30,
	}
}

func validEnter(m string) bool {
	switch m {
	case EnterDown, EnterRight, EnterUp, EnterLeft, EnterNone:
		return true
	}
	return false
}

func validTheme(t string) bool { return t == ThemeLight || t == ThemeDark || t == ThemeSystem }

func validPalette(p string) bool {
	for _, x := range Palettes {
		if x == p {
			return true
		}
	}
	return false
}

// Validate checks values typed by the user and returns a short Russian error for the dialog.
func (s Settings) Validate() error {
	switch {
	case utf8.RuneCountInString(strings.TrimSpace(s.UserName)) > MaxUserNameLen:
		return fmt.Errorf("имя пользователя длиннее %d символов", MaxUserNameLen)
	case !validTheme(s.Theme):
		return fmt.Errorf("неизвестная тема: %q", s.Theme)
	case !validPalette(s.Palette):
		return fmt.Errorf("неизвестный цвет оформления: %q", s.Palette)
	case strings.TrimSpace(s.FontFamily) == "":
		return fmt.Errorf("не выбран шрифт")
	case s.FontSize < MinFontSize || s.FontSize > MaxFontSize:
		return fmt.Errorf("размер шрифта должен быть от %d до %d", MinFontSize, MaxFontSize)
	case s.NewSheetCount < 1 || s.NewSheetCount > MaxNewSheets:
		return fmt.Errorf("число листов должно быть от 1 до %d", MaxNewSheets)
	case s.MaxIterations < 1 || s.MaxIterations > MaxIterations:
		return fmt.Errorf("число итераций должно быть от 1 до %d", MaxIterations)
	case !(s.MaxChange > 0 && s.MaxChange <= 1):
		return fmt.Errorf("относительная погрешность должна быть больше 0 и не больше 1")
	case !validEnter(s.EnterMove):
		return fmt.Errorf("неизвестное направление после Enter: %q", s.EnterMove)
	case s.NumberLocale != LocaleEN && s.NumberLocale != LocaleRU:
		return fmt.Errorf("неизвестный формат чисел: %q", s.NumberLocale)
	case s.DefaultZoom < MinZoom || s.DefaultZoom > MaxZoom:
		return fmt.Errorf("масштаб должен быть от %d до %d%%", MinZoom, MaxZoom)
	case s.AutoSaveMinutes < MinAutoSaveMins || s.AutoSaveMinutes > MaxAutoSaveMins:
		return fmt.Errorf("интервал автосохранения должен быть от %d до %d мин", MinAutoSaveMins, MaxAutoSaveMins)
	case s.RecentLimit < 0 || s.RecentLimit > MaxRecentFiles:
		return fmt.Errorf("число последних файлов должно быть от 0 до %d", MaxRecentFiles)
	case s.KeepVersions < 0 || s.KeepVersions > MaxVersions:
		return fmt.Errorf("число версий должно быть от 0 до %d", MaxVersions)
	}
	if s.DefaultFolder != "" {
		info, err := os.Stat(s.DefaultFolder)
		if err != nil || !info.IsDir() {
			return fmt.Errorf("папка не найдена: %s", s.DefaultFolder)
		}
	}
	return nil
}

// normalized trims text and replaces out-of-range values from an older or hand-edited file with defaults.
func (s Settings) normalized() Settings {
	d := Defaults()
	s.UserName = strings.TrimSpace(s.UserName)
	if utf8.RuneCountInString(s.UserName) > MaxUserNameLen {
		s.UserName = string([]rune(s.UserName)[:MaxUserNameLen])
	}
	s.FontFamily = strings.TrimSpace(s.FontFamily)
	if !validTheme(s.Theme) {
		s.Theme = d.Theme
	}
	if !validPalette(s.Palette) {
		s.Palette = d.Palette
	}
	if s.FontFamily == "" {
		s.FontFamily = d.FontFamily
	}
	if s.FontSize < MinFontSize || s.FontSize > MaxFontSize {
		s.FontSize = d.FontSize
	}
	if s.NewSheetCount < 1 || s.NewSheetCount > MaxNewSheets {
		s.NewSheetCount = d.NewSheetCount
	}
	if s.MaxIterations < 1 || s.MaxIterations > MaxIterations {
		s.MaxIterations = d.MaxIterations
	}
	if !(s.MaxChange > 0 && s.MaxChange <= 1) {
		s.MaxChange = d.MaxChange
	}
	if s.NumberLocale != LocaleEN && s.NumberLocale != LocaleRU {
		s.NumberLocale = d.NumberLocale
	}
	if !validEnter(s.EnterMove) {
		s.EnterMove = d.EnterMove
	}
	if s.DefaultZoom < MinZoom || s.DefaultZoom > MaxZoom {
		s.DefaultZoom = d.DefaultZoom
	}
	if s.AutoSaveMinutes < MinAutoSaveMins || s.AutoSaveMinutes > MaxAutoSaveMins {
		s.AutoSaveMinutes = d.AutoSaveMinutes
	}
	if s.RecentLimit < 0 || s.RecentLimit > MaxRecentFiles {
		s.RecentLimit = d.RecentLimit
	}
	if s.KeepVersions < 0 || s.KeepVersions > MaxVersions {
		s.KeepVersions = d.KeepVersions
	}
	if s.DefaultFolder != "" {
		if info, err := os.Stat(s.DefaultFolder); err != nil || !info.IsDir() {
			s.DefaultFolder = ""
		}
	}
	return s
}

// Store reads and writes settings.json.
type Store struct {
	env platform.Environment
}

// NewStore creates a Store in env's config directory.
func NewStore(env platform.Environment) *Store { return &Store{env: env} }

func (st *Store) path() (string, error) {
	dir, err := st.env.ConfigDir()
	if err != nil {
		return "", fmt.Errorf("settings: config dir: %w", err)
	}
	return filepath.Join(dir, fileName), nil
}

// Load returns the saved settings, or defaults when the file is missing or unreadable.
// Fields absent from the file keep their defaults.
func (st *Store) Load() (Settings, error) {
	p, err := st.path()
	if err != nil {
		return Defaults(), err
	}
	raw, err := os.ReadFile(p)
	if errors.Is(err, fs.ErrNotExist) {
		return Defaults(), nil
	}
	if err != nil {
		return Defaults(), fmt.Errorf("settings: read: %w", err)
	}
	s := Defaults()
	if err := json.Unmarshal(raw, &s); err != nil {
		return Defaults(), fmt.Errorf("settings: parse %s: %w", p, err)
	}
	return s.normalized(), nil
}

// Save validates s and writes it atomically.
func (st *Store) Save(s Settings) (Settings, error) {
	s.UserName = strings.TrimSpace(s.UserName)
	s.FontFamily = strings.TrimSpace(s.FontFamily)
	s.DefaultFolder = strings.TrimSpace(s.DefaultFolder)
	if err := s.Validate(); err != nil {
		return s, err
	}
	p, err := st.path()
	if err != nil {
		return s, err
	}
	if err := platform.EnsureDir(filepath.Dir(p)); err != nil {
		return s, err
	}
	raw, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return s, fmt.Errorf("settings: encode: %w", err)
	}
	tmp, err := os.CreateTemp(filepath.Dir(p), ".settings-*.json")
	if err != nil {
		return s, fmt.Errorf("settings: temp file: %w", err)
	}
	tmpName := tmp.Name()
	defer func() { _ = os.Remove(tmpName) }()
	if _, err := tmp.Write(append(raw, '\n')); err != nil {
		_ = tmp.Close()
		return s, fmt.Errorf("settings: write: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return s, fmt.Errorf("settings: close: %w", err)
	}
	if err := os.Rename(tmpName, p); err != nil {
		return s, fmt.Errorf("settings: replace: %w", err)
	}
	return s, nil
}
