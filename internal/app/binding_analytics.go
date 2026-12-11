package app

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	wailsruntime "github.com/wailsapp/wails/v2/pkg/runtime"

	"opengrid/internal/app/dto"
	"opengrid/internal/core/analysis"
	"opengrid/internal/core/command"
	"opengrid/internal/core/coord"
	"opengrid/internal/core/io/csvio"
	"opengrid/internal/core/io/dataio"
	"opengrid/internal/core/storage"
	"opengrid/internal/core/style"
	"opengrid/internal/core/value"
	"opengrid/internal/core/workbook"
)

// maxDownload caps "import from the internet".
const maxDownload = 100 << 20

// ---------- JSON / XML / URL import ----------

// ImportDataDialog asks for a JSON, JSON Lines or XML file and imports it to a new sheet.
func (a *App) ImportDataDialog() (dto.DataImportResult, error) {
	if a.ctx == nil {
		return dto.DataImportResult{}, fmt.Errorf("app: desktop runtime not initialized")
	}
	path, err := wailsruntime.OpenFileDialog(a.ctx, wailsruntime.OpenDialogOptions{
		DefaultDirectory: a.dialogDir(),
		Title:            "Импорт JSON или XML",
		Filters: []wailsruntime.FileFilter{
			{DisplayName: "JSON и XML (*.json, *.jsonl, *.xml)", Pattern: "*.json;*.jsonl;*.ndjson;*.xml"},
			{DisplayName: "Все файлы (*.*)", Pattern: "*.*"},
		},
	})
	if err != nil || path == "" {
		return dto.DataImportResult{Mutation: a.GetWorkbookMetaAsMutation()}, err
	}
	return a.ImportDataFile(path)
}

// ImportDataFile imports a JSON / JSON Lines / XML file to a new sheet (one undo step).
func (a *App) ImportDataFile(path string) (dto.DataImportResult, error) {
	raw, err := readLimited(path)
	if err != nil {
		return dto.DataImportResult{}, err
	}
	tb, err := parseStructured(raw, filepath.Ext(path))
	if err != nil {
		return dto.DataImportResult{}, err
	}
	base := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	return a.addTableSheet(base, tb)
}

func readLimited(path string) ([]byte, error) {
	st, err := os.Stat(path)
	if err != nil {
		return nil, fmt.Errorf("не удалось открыть файл: %w", err)
	}
	if st.Size() > maxDownload {
		return nil, fmt.Errorf("файл больше %d МБ", maxDownload>>20)
	}
	return os.ReadFile(path)
}

// parseStructured picks JSON or XML by extension, then by the first character.
func parseStructured(raw []byte, ext string) (dataio.Table, error) {
	ext = strings.ToLower(ext)
	if ext == ".xml" {
		return dataio.ParseXML(raw)
	}
	if ext == ".json" || ext == ".jsonl" || ext == ".ndjson" {
		return dataio.ParseJSON(raw)
	}
	t := bytes.TrimLeft(bytes.TrimPrefix(raw, []byte("\xef\xbb\xbf")), " \t\r\n")
	if len(t) > 0 && t[0] == '<' {
		return dataio.ParseXML(raw)
	}
	return dataio.ParseJSON(raw)
}

// tableSheet builds a formatted sheet from a flat table: bold frozen header, filter, widths.
func (a *App) tableSheet(name string, tb dataio.Table) *workbook.Sheet {
	sh := workbook.NewSheet(a.nextSheetIDLocked(), a.uniqueSheetNameLocked(truncRunes(name, 28)))
	hdr := a.wb.Styles.Intern(style.Style{Font: style.Font{Bold: true}, FillColor: "#E2E8F0"})
	date := a.wb.Styles.Intern(style.Style{NumFmt: "dd.mm.yyyy"})
	widths := make([]int, len(tb.Headers))
	for c, h := range tb.Headers {
		ref := coord.CellRef{Row: 0, Col: int32(c)}
		sh.Grid.SetValue(ref, value.String(h))
		setCellStyle(sh, ref, hdr)
		widths[c] = min(utf8.RuneCountInString(h)+2, 30)
	}
	for r, row := range tb.Rows {
		for c, v := range row {
			if v.IsEmpty() {
				continue
			}
			sh.Grid.SetValue(coord.CellRef{Row: int32(r + 1), Col: int32(c)}, v)
			if r < 200 {
				widths[c] = max(widths[c], min(utf8.RuneCountInString(v.DisplayString()), 50))
			}
		}
	}
	// ISO dates were converted to serial numbers; give those columns a date format.
	for c := range tb.Headers {
		if c >= len(tb.DateCols) || !tb.DateCols[c] {
			continue
		}
		for r := range tb.Rows {
			if tb.Rows[r][c].Kind == value.KindNumber {
				setCellStyle(sh, coord.CellRef{Row: int32(r + 1), Col: int32(c)}, date)
			}
		}
		widths[c] = max(widths[c], 10)
	}
	for c, w := range widths {
		sh.SetColWidth(int32(c), float64(max(w, 6))*7.5+12)
	}
	sh.Freeze = workbook.FreezePanes{Rows: 1}
	if len(tb.Headers) > 0 {
		af := coord.RangeRef{End: coord.CellRef{Row: int32(len(tb.Rows)), Col: int32(len(tb.Headers) - 1)}}
		sh.AutoFilterRange = &af
	}
	return sh
}

func (a *App) addTableSheet(name string, tb dataio.Table) (dto.DataImportResult, error) {
	if len(tb.Rows)+1 > int(coord.MaxRows) || len(tb.Headers) > int(coord.MaxCols) {
		return dto.DataImportResult{}, fmt.Errorf("таблица не помещается на лист")
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := a.checkWorkbookStructureLocked(); err != nil {
		return dto.DataImportResult{}, err
	}
	sh := a.tableSheet(name, tb)
	if _, err := a.history.Execute(a.wb, &command.AddPopulatedSheetCommand{LabelText: "Импорт данных", Sheet: sh}); err != nil {
		return dto.DataImportResult{}, err
	}
	return dto.DataImportResult{
		Mutation:  a.mutationRespLocked(sh.ID, true),
		SheetName: sh.Name,
		Rows:      len(tb.Rows),
		Cols:      len(tb.Headers),
		Path:      tb.Path,
	}, nil
}

var googleSheetRe = regexp.MustCompile(`^https://docs\.google\.com/spreadsheets/d/([A-Za-z0-9_-]+)`)

// sourceURL turns a Google Sheets link into its CSV export link; other links are kept.
func sourceURL(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	u, err := url.Parse(s)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return "", fmt.Errorf("нужна ссылка, начинающаяся с http:// или https://")
	}
	if m := googleSheetRe.FindStringSubmatch(s); m != nil {
		gid := u.Query().Get("gid")
		if frag, ok := strings.CutPrefix(u.Fragment, "gid="); ok && gid == "" {
			gid = frag
		}
		out := "https://docs.google.com/spreadsheets/d/" + m[1] + "/export?format=csv"
		if gid != "" {
			out += "&gid=" + url.QueryEscape(gid)
		}
		return out, nil
	}
	return s, nil
}

// ImportFromURL downloads JSON, XML or CSV (including a Google Sheets link opened
// for "anyone with the link") into a new sheet.
func (a *App) ImportFromURL(link string) (dto.DataImportResult, error) {
	src, err := sourceURL(link)
	if err != nil {
		return dto.DataImportResult{}, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, src, nil)
	if err != nil {
		return dto.DataImportResult{}, err
	}
	req.Header.Set("User-Agent", "OpenGrid")
	req.Header.Set("Accept", "application/json, text/csv, application/xml, text/xml, */*")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return dto.DataImportResult{}, fmt.Errorf("не удалось загрузить: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		if strings.Contains(src, "docs.google.com") {
			return dto.DataImportResult{}, fmt.Errorf("таблица Google недоступна (код %d): откройте доступ «Все, у кого есть ссылка»", resp.StatusCode)
		}
		return dto.DataImportResult{}, fmt.Errorf("сервер ответил кодом %d", resp.StatusCode)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxDownload+1))
	if err != nil {
		return dto.DataImportResult{}, fmt.Errorf("не удалось загрузить: %w", err)
	}
	if len(raw) > maxDownload {
		return dto.DataImportResult{}, fmt.Errorf("ответ больше %d МБ", maxDownload>>20)
	}
	return a.importDownloaded(raw, resp.Header.Get("Content-Type"), src)
}

func (a *App) importDownloaded(raw []byte, contentType, src string) (dto.DataImportResult, error) {
	name := "Из интернета"
	if u, err := url.Parse(src); err == nil {
		if b := strings.TrimSuffix(filepath.Base(u.Path), filepath.Ext(u.Path)); b != "" && b != "." && b != "/" && b != "export" {
			name = b
		}
	}
	ct := strings.ToLower(contentType)
	trimmed := bytes.TrimLeft(bytes.TrimPrefix(raw, []byte("\xef\xbb\xbf")), " \t\r\n")
	if strings.Contains(ct, "html") || bytes.HasPrefix(bytes.ToLower(trimmed), []byte("<!doctype html")) || bytes.HasPrefix(bytes.ToLower(trimmed), []byte("<html")) {
		return dto.DataImportResult{}, fmt.Errorf("по ссылке веб-страница, а не данные. Нужна ссылка на JSON, XML или CSV")
	}
	isCSV := strings.Contains(ct, "csv") || (len(trimmed) > 0 && trimmed[0] != '{' && trimmed[0] != '[' && trimmed[0] != '<')
	if !isCSV {
		tb, err := parseStructured(raw, "")
		if err != nil {
			return dto.DataImportResult{}, err
		}
		return a.addTableSheet(name, tb)
	}
	wb, err := csvio.Read(bytes.NewReader(raw), csvio.ReadOptions{SheetName: name})
	if err != nil {
		return dto.DataImportResult{}, err
	}
	if len(wb.Sheets) == 0 {
		return dto.DataImportResult{}, fmt.Errorf("пустой CSV")
	}
	tb := sheetToTable(wb.Sheets[0])
	return a.addTableSheet(name, tb)
}

// sheetToTable reads a loaded CSV sheet back as header + rows.
func sheetToTable(sh *workbook.Sheet) dataio.Table {
	b, ok := sh.Grid.UsedBounds()
	if !ok {
		return dataio.Table{}
	}
	var tb dataio.Table
	for c := int32(0); c <= b.End.Col; c++ {
		h := strings.TrimSpace(sh.ValueAt(coord.CellRef{Row: 0, Col: c}).DisplayString())
		if h == "" {
			h = "Столбец " + strconv.Itoa(int(c)+1)
		}
		tb.Headers = append(tb.Headers, h)
	}
	for r := int32(1); r <= b.End.Row; r++ {
		row := make([]value.Value, len(tb.Headers))
		for c := range row {
			row[c] = sh.ValueAt(coord.CellRef{Row: r, Col: int32(c)})
		}
		tb.Rows = append(tb.Rows, row)
	}
	return tb
}

// ---------- Column profile ----------

// ProfileColumn describes the first column of the range: types, gaps, uniques, distribution.
func (a *App) ProfileColumn(sheetID string, r1, c1, r2, c2 int32) (dto.ColumnProfileDTO, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	sh, err := a.wb.SheetByID(sheetID)
	if err != nil {
		return dto.ColumnProfileDTO{}, err
	}
	rg := coord.RangeRef{Start: coord.CellRef{Row: r1, Col: c1}, End: coord.CellRef{Row: r2, Col: c2}}.Normalize()
	col := rg.Start.Col
	if ub, ok := sh.Grid.UsedBounds(); ok {
		rg.Start.Row = max(rg.Start.Row, ub.Start.Row)
		rg.End.Row = min(rg.End.Row, ub.End.Row)
	}
	if rg.End.Row < rg.Start.Row {
		return dto.ColumnProfileDTO{}, fmt.Errorf("в столбце нет данных")
	}
	if rg.End.Row-rg.Start.Row > 2_000_000 {
		return dto.ColumnProfileDTO{}, fmt.Errorf("слишком длинный столбец")
	}
	first := sh.ValueAt(coord.CellRef{Row: rg.Start.Row, Col: col})
	header := ""
	start := rg.Start.Row
	if first.Kind == value.KindString && rg.End.Row > rg.Start.Row && a.looksLikeHeaderLocked(sh, rg.Start.Row, col) {
		header = first.Str
		start++
	}
	vals := make([]value.Value, 0, rg.End.Row-start+1)
	for r := start; r <= rg.End.Row; r++ {
		vals = append(vals, sh.ValueAt(coord.CellRef{Row: r, Col: col}))
	}
	return dto.ColumnProfileDTO{
		Column:   coord.ColToName(col),
		Header:   header,
		FirstRow: start + 1,
		LastRow:  rg.End.Row + 1,
		Stats:    analysis.ProfileColumnStats(vals),
	}, nil
}

// looksLikeHeaderLocked: the first row of the data region, or the autofilter's header row.
func (a *App) looksLikeHeaderLocked(sh *workbook.Sheet, row, col int32) bool {
	if af := sh.AutoFilterRange; af != nil && af.Start.Row == row {
		return true
	}
	if ub, ok := sh.Grid.UsedBounds(); ok && ub.Start.Row == row {
		return true
	}
	// A text cell above numbers.
	return sh.ValueAt(coord.CellRef{Row: row + 1, Col: col}).Kind == value.KindNumber
}

// ---------- Fix types ----------

// FixTypes converts numbers and dates stored as text in the range and trims spaces
// around text (one undo step). Cells formatted as Text ("@") and formulas are left alone.
func (a *App) FixTypes(sheetID string, r1, c1, r2, c2 int32) (dto.FixTypesResult, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	rg := coord.RangeRef{Start: coord.CellRef{Row: r1, Col: c1}, End: coord.CellRef{Row: r2, Col: c2}}.Normalize()
	if err := a.checkRangeEditableLocked(sheetID, rg); err != nil {
		return dto.FixTypesResult{}, err
	}
	sh, err := a.wb.SheetByID(sheetID)
	if err != nil {
		return dto.FixTypesResult{}, err
	}
	var res dto.FixTypesResult
	var cmds []command.Command
	sh.Grid.RangeRect(rg, func(ref coord.CellRef, rec storage.CellRecord) bool {
		if rec.FormulaID != 0 || rec.Kind != value.KindString {
			return true
		}
		if st := a.wb.Styles.Get(sh.EffectiveStyleID(ref, rec.StyleID)); st.NumFmt == "@" {
			return true
		}
		s := sh.ValueAt(ref).Str
		t := strings.TrimSpace(strings.ReplaceAll(s, " ", " "))
		raw := ""
		switch {
		case t == "":
			return true
		case isNumberText(t):
			n, _ := analysis.ParseTextNumberCandidate(t)
			raw = strconv.FormatFloat(n, 'g', 15, 64)
			res.Numbers++
		case isDateText(t):
			raw = t
			res.Dates++
		case t != s:
			raw = "'" + t
			res.Trimmed++
		default:
			return true
		}
		cmds = append(cmds, &command.SetCellInputCommand{SheetID: sheetID, Ref: ref, Raw: raw})
		return len(cmds) < 1_000_000
	})
	if len(cmds) == 0 {
		res.Mutation = a.mutationRespLocked(sheetID, false)
		return res, nil
	}
	if _, err := a.history.Execute(a.wb, &command.BatchCommand{Name: "Исправить типы", Commands: cmds}); err != nil {
		return dto.FixTypesResult{}, err
	}
	res.Mutation = a.mutationRespLocked(sheetID, true)
	return res, nil
}

func isNumberText(s string) bool {
	_, ok := analysis.ParseTextNumberCandidate(s)
	return ok
}

var dateTextRe = regexp.MustCompile(`^(\d{1,2}\.\d{1,2}\.\d{4}|\d{4}-\d{2}-\d{2}|\d{1,2}/\d{1,2}/\d{4})$`)

func isDateText(s string) bool {
	return dateTextRe.MatchString(s) && value.ParseUserInput(s).IsDate
}

// ---------- Split by regular expression ----------

// RegexSplitColumn splits the first column of the range by a pattern (or extracts its
// groups) into new columns inserted to the right (one undo step).
func (a *App) RegexSplitColumn(req dto.RegexSplitRequest) (dto.MutationResponse, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := a.checkSheetEditableLocked(req.SheetID); err != nil {
		return dto.MutationResponse{}, err
	}
	sh, err := a.wb.SheetByID(req.SheetID)
	if err != nil {
		return dto.MutationResponse{}, err
	}
	r1, r2 := min(req.R1, req.R2), max(req.R1, req.R2)
	if ub, ok := sh.Grid.UsedBounds(); ok {
		r2 = min(r2, ub.End.Row)
	}
	if r2-r1 > 1_000_000 {
		return dto.MutationResponse{}, fmt.Errorf("слишком много строк")
	}
	texts := make([]string, 0, r2-r1+1)
	for r := r1; r <= r2; r++ {
		texts = append(texts, sh.ValueAt(coord.CellRef{Row: r, Col: req.Col}).DisplayString())
	}
	parts, width, err := analysis.RegexSplit(texts, req.Pattern, req.Mode)
	if err != nil {
		return dto.MutationResponse{}, err
	}
	if width == 0 {
		return dto.MutationResponse{}, fmt.Errorf("шаблон ничего не нашёл")
	}
	if req.Col+int32(width) >= coord.MaxCols {
		return dto.MutationResponse{}, fmt.Errorf("не хватает столбцов справа")
	}
	cmds := []command.Command{&command.InsertColsCommand{SheetID: req.SheetID, AtCol: req.Col + 1, Count: int32(width)}}
	for i, row := range parts {
		for j, p := range row {
			if p == "" {
				continue
			}
			cmds = append(cmds, &command.SetCellInputCommand{
				SheetID: req.SheetID,
				Ref:     coord.CellRef{Row: r1 + int32(i), Col: req.Col + 1 + int32(j)},
				Raw:     literalInput(p),
			})
		}
	}
	if _, err := a.history.Execute(a.wb, &command.BatchCommand{Name: "Разбить по шаблону", Commands: cmds}); err != nil {
		return dto.MutationResponse{}, err
	}
	return a.mutationRespLocked(req.SheetID, true), nil
}

// literalInput keeps a piece of text from being read as a formula.
func literalInput(s string) string {
	formulaLike := strings.HasPrefix(s, "=") || strings.HasPrefix(s, "+") || strings.HasPrefix(s, "-")
	if formulaLike && !isNumberText(s) {
		return "'" + s
	}
	return s
}

// ---------- Descriptive statistics and regression ----------

type statLine struct {
	label string
	f     string // %[1]s is the quoted range
}

var descriptiveLines = []statLine{
	{"Среднее", "=AVERAGE(%[1]s)"},
	{"Стандартная ошибка", "=STDEV.S(%[1]s)/SQRT(COUNT(%[1]s))"},
	{"Медиана", "=MEDIAN(%[1]s)"},
	{"Мода", "=IFERROR(MODE.SNGL(%[1]s),\"—\")"},
	{"Стандартное отклонение", "=STDEV.S(%[1]s)"},
	{"Дисперсия выборки", "=VAR.S(%[1]s)"},
	{"Эксцесс", "=IFERROR(KURT(%[1]s),\"—\")"},
	{"Асимметричность", "=IFERROR(SKEW(%[1]s),\"—\")"},
	{"Интервал", "=MAX(%[1]s)-MIN(%[1]s)"},
	{"Минимум", "=MIN(%[1]s)"},
	{"Максимум", "=MAX(%[1]s)"},
	{"Сумма", "=SUM(%[1]s)"},
	{"Счёт", "=COUNT(%[1]s)"},
}

// DescriptiveStats writes the "Описательная статистика" table for each column of the
// range to a new sheet. The results are formulas, so they follow the source data.
func (a *App) DescriptiveStats(req dto.StatsRequest) (dto.MutationResponse, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := a.checkWorkbookStructureLocked(); err != nil {
		return dto.MutationResponse{}, err
	}
	src, rg, err := a.parseSheetRangeLocked(req.SheetID, req.Range)
	if err != nil {
		return dto.MutationResponse{}, err
	}
	rg = rg.Normalize()
	if rg.End.Col-rg.Start.Col >= 50 {
		return dto.MutationResponse{}, fmt.Errorf("не больше 50 столбцов")
	}
	dataStart := rg.Start.Row
	if req.HasHeader {
		dataStart++
	}
	if dataStart > rg.End.Row {
		return dto.MutationResponse{}, fmt.Errorf("в диапазоне нет данных")
	}
	sh := workbook.NewSheet(a.nextSheetIDLocked(), a.uniqueSheetNameLocked("Статистика"))
	bold := a.wb.Styles.Intern(style.Style{Font: style.Font{Bold: true}, FillColor: "#E2E8F0"})
	num := a.wb.Styles.Intern(style.Style{NumFmt: "0.0000"})
	sh.SetColWidth(0, 190)
	for i, ln := range descriptiveLines {
		sh.Grid.SetValue(coord.CellRef{Row: int32(i + 1), Col: 0}, value.String(ln.label))
	}
	setCellStyle(sh, coord.CellRef{}, bold)
	prefix := coord.QuoteSheetName(src.Name) + "!"
	for c := rg.Start.Col; c <= rg.End.Col; c++ {
		out := c - rg.Start.Col + 1
		name := "Столбец " + coord.ColToName(c)
		if req.HasHeader {
			if h := strings.TrimSpace(src.ValueAt(coord.CellRef{Row: rg.Start.Row, Col: c}).DisplayString()); h != "" {
				name = h
			}
		}
		ref := coord.CellRef{Row: 0, Col: out}
		sh.Grid.SetValue(ref, value.String(name))
		setCellStyle(sh, ref, bold)
		sh.SetColWidth(out, 120)
		cols := coord.ColToName(c)
		rng := fmt.Sprintf("%s$%s$%d:$%s$%d", prefix, cols, dataStart+1, cols, rg.End.Row+1)
		for i, ln := range descriptiveLines {
			st := num
			if ln.label == "Счёт" {
				st = 0
			}
			setCellFormula(sh, coord.CellRef{Row: int32(i + 1), Col: out}, fmt.Sprintf(ln.f, rng), st)
		}
	}
	if _, err := a.history.Execute(a.wb, &command.AddPopulatedSheetCommand{LabelText: "Описательная статистика", Sheet: sh}); err != nil {
		return dto.MutationResponse{}, err
	}
	return a.mutationRespLocked(sh.ID, true), nil
}

// Regression fits Y on X by least squares and writes the "Вывод итогов" report to a
// new sheet: regression statistics, ANOVA and coefficients with p-values and 95% bounds.
func (a *App) Regression(req dto.RegressionRequest) (dto.MutationResponse, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := a.checkWorkbookStructureLocked(); err != nil {
		return dto.MutationResponse{}, err
	}
	ySh, yRg, err := a.parseSheetRangeLocked(req.SheetID, req.YRange)
	if err != nil {
		return dto.MutationResponse{}, fmt.Errorf("диапазон Y: %w", err)
	}
	xSh, xRg, err := a.parseSheetRangeLocked(req.SheetID, req.XRange)
	if err != nil {
		return dto.MutationResponse{}, fmt.Errorf("диапазон X: %w", err)
	}
	yRg, xRg = yRg.Normalize(), xRg.Normalize()
	if yRg.Start.Col != yRg.End.Col {
		return dto.MutationResponse{}, fmt.Errorf("диапазон Y — это один столбец")
	}
	if yRg.End.Row-yRg.Start.Row != xRg.End.Row-xRg.Start.Row {
		return dto.MutationResponse{}, fmt.Errorf("в диапазонах Y и X должно быть одинаковое число строк")
	}
	if yRg.End.Row-yRg.Start.Row > 1_000_000 {
		return dto.MutationResponse{}, fmt.Errorf("слишком много строк")
	}
	skip := int32(0)
	if req.HasHeader {
		skip = 1
	}
	k := int(xRg.End.Col - xRg.Start.Col + 1)
	var ys []value.Value
	var xs [][]value.Value
	for i := skip; i <= yRg.End.Row-yRg.Start.Row; i++ {
		ys = append(ys, ySh.ValueAt(coord.CellRef{Row: yRg.Start.Row + i, Col: yRg.Start.Col}))
		row := make([]value.Value, k)
		for j := range k {
			row[j] = xSh.ValueAt(coord.CellRef{Row: xRg.Start.Row + i, Col: xRg.Start.Col + int32(j)})
		}
		xs = append(xs, row)
	}
	fit, err := analysis.LinearRegression(ys, xs)
	if err != nil {
		return dto.MutationResponse{}, err
	}
	names := make([]string, k)
	for j := range k {
		names[j] = "Переменная X " + strconv.Itoa(j+1)
		if req.HasHeader {
			if h := strings.TrimSpace(xSh.ValueAt(coord.CellRef{Row: xRg.Start.Row, Col: xRg.Start.Col + int32(j)}).DisplayString()); h != "" {
				names[j] = h
			}
		}
	}

	sh := workbook.NewSheet(a.nextSheetIDLocked(), a.uniqueSheetNameLocked("Регрессия"))
	bold := a.wb.Styles.Intern(style.Style{Font: style.Font{Bold: true}})
	head := a.wb.Styles.Intern(style.Style{Font: style.Font{Bold: true}, FillColor: "#E2E8F0"})
	num := a.wb.Styles.Intern(style.Style{NumFmt: "0.0000"})
	widths := []float64{190, 110, 110, 110, 110, 110, 110}
	for c, w := range widths {
		sh.SetColWidth(int32(c), w)
	}
	put := func(r, c int32, v any, st uint32) {
		ref := coord.CellRef{Row: r, Col: c}
		switch x := v.(type) {
		case string:
			if strings.HasPrefix(x, "=") {
				setCellFormula(sh, ref, x, st)
				return
			}
			sh.Grid.SetValue(ref, value.String(x))
		case float64:
			sh.Grid.SetValue(ref, value.Number(x))
		case int:
			sh.Grid.SetValue(ref, value.Number(float64(x)))
		}
		setCellStyle(sh, ref, st)
	}
	put(0, 0, "ВЫВОД ИТОГОВ", bold)
	put(2, 0, "Регрессионная статистика", head)
	put(2, 1, "", head)
	stats := []struct {
		l string
		v float64
	}{{"Множественный R", fit.MultR}, {"R-квадрат", fit.R2}, {"Нормированный R-квадрат", fit.AdjR2}, {"Стандартная ошибка", fit.SE}, {"Наблюдения", float64(fit.N)}}
	for i, s := range stats {
		put(int32(3+i), 0, s.l, 0)
		st := num
		if i == 4 {
			st = 0
		}
		put(int32(3+i), 1, s.v, st)
	}
	// ANOVA.
	dfReg, dfRes := fit.K, fit.N-fit.K-1
	put(9, 0, "Дисперсионный анализ", bold)
	for c, h := range []string{"", "df", "SS", "MS", "F", "Значимость F"} {
		put(10, int32(c), h, head)
	}
	put(11, 0, "Регрессия", 0)
	put(11, 1, dfReg, 0)
	put(11, 2, fit.SSReg, num)
	put(11, 3, "=C12/B12", num)
	put(11, 4, "=D12/D13", num)
	put(11, 5, "=F.DIST.RT(E12,B12,B13)", num)
	put(12, 0, "Остаток", 0)
	put(12, 1, dfRes, 0)
	put(12, 2, fit.SSRes, num)
	put(12, 3, "=C13/B13", num)
	put(13, 0, "Итого", 0)
	put(13, 1, "=B12+B13", 0)
	put(13, 2, "=C12+C13", num)
	// Coefficients.
	for c, h := range []string{"", "Коэффициенты", "Стандартная ошибка", "t-статистика", "P-значение", "Нижние 95%", "Верхние 95%"} {
		put(15, int32(c), h, head)
	}
	for i := range fit.Coef {
		r := int32(16 + i)
		label := "Y-пересечение"
		if i > 0 {
			label = names[i-1]
		}
		row := strconv.Itoa(int(r) + 1)
		put(r, 0, label, 0)
		put(r, 1, fit.Coef[i], num)
		put(r, 2, fit.StdErr[i], num)
		put(r, 3, "=B"+row+"/C"+row, num)
		put(r, 4, "=T.DIST.2T(ABS(D"+row+"),$B$13)", num)
		put(r, 5, "=B"+row+"-T.INV.2T(0.05,$B$13)*C"+row, num)
		put(r, 6, "=B"+row+"+T.INV.2T(0.05,$B$13)*C"+row, num)
	}
	if fit.Skipped > 0 {
		put(int32(17+len(fit.Coef)), 0, fmt.Sprintf("Пропущено строк без чисел: %d", fit.Skipped), 0)
	}
	if _, err := a.history.Execute(a.wb, &command.AddPopulatedSheetCommand{LabelText: "Регрессия", Sheet: sh}); err != nil {
		return dto.MutationResponse{}, err
	}
	return a.mutationRespLocked(sh.ID, true), nil
}
