package app

import (
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"opengrid/internal/app/dto"
	"opengrid/internal/core/analysis"
	"opengrid/internal/core/coord"
	"opengrid/internal/core/value"
	"opengrid/internal/core/workbook"
)

func fill(t *testing.T, a *App, sheetID string, rows [][]string) {
	t.Helper()
	for r, row := range rows {
		for c, raw := range row {
			if raw == "" {
				continue
			}
			if _, err := a.SetCellInput(sheetID, int32(r), int32(c), raw); err != nil {
				t.Fatal(err)
			}
		}
	}
}

func lastSheet(a *App) *workbook.Sheet { return a.wb.Sheets[len(a.wb.Sheets)-1] }

func at(sh *workbook.Sheet, a1 string) value.Value {
	ref, err := coord.ParseA1(a1)
	if err != nil {
		panic(err)
	}
	return sh.ValueAt(ref)
}

func TestImportJSONFileAndURL(t *testing.T) {
	a := newTestApp(t)
	path := filepath.Join(t.TempDir(), "zz_клиенты.json")
	body := `{"items":[{"id":1,"name":"Альфа","inn":"0012345678","since":"2026-03-01"},{"id":2,"name":"Бета"}]}`
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	res, err := a.ImportDataFile(path)
	if err != nil {
		t.Fatal(err)
	}
	sh := lastSheet(a)
	if res.Rows != 2 || res.Cols != 4 || res.Path != "items" || sh.Name != "zz_клиенты" {
		t.Fatalf("result %+v name %q", res, sh.Name)
	}
	if at(sh, "C2").Str != "0012345678" || at(sh, "B3").Str != "Бета" || at(sh, "D2").Kind != value.KindNumber {
		t.Fatalf("cells %v %v %v", at(sh, "C2"), at(sh, "B3"), at(sh, "D2"))
	}
	if st := a.wb.Styles.Get(sh.Grid.GetRecord(coord.CellRef{Row: 1, Col: 3}).StyleID); st.NumFmt != "dd.mm.yyyy" {
		t.Fatalf("date format %q", st.NumFmt)
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/data.csv":
			w.Header().Set("Content-Type", "text/csv")
			_, _ = w.Write([]byte("Город;Сумма\nАльфа;1,5\nБета;2\n"))
		case "/page":
			w.Header().Set("Content-Type", "text/html")
			_, _ = w.Write([]byte("<!doctype html><p>"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	res, err = a.ImportFromURL(srv.URL + "/data.csv")
	if err != nil {
		t.Fatal(err)
	}
	sh = lastSheet(a)
	if res.Rows != 2 || sh.Name != "data" || at(sh, "A1").Str != "Город" || at(sh, "B2").Num != 1.5 {
		t.Fatalf("csv %+v %v", res, at(sh, "B2"))
	}
	if _, err := a.ImportFromURL(srv.URL + "/page"); err == nil || !strings.Contains(err.Error(), "web page") {
		t.Fatalf("html: %v", err)
	}
	if _, err := a.ImportFromURL(srv.URL + "/missing"); err == nil {
		t.Fatal("404 must fail")
	}
	if _, err := a.ImportFromURL("file:///etc/passwd"); err == nil {
		t.Fatal("only http(s)")
	}
}

func TestGoogleSheetsLink(t *testing.T) {
	got, err := sourceURL("https://docs.google.com/spreadsheets/d/AbC-12_x/edit#gid=42")
	if err != nil || got != "https://docs.google.com/spreadsheets/d/AbC-12_x/export?format=csv&gid=42" {
		t.Fatalf("%q %v", got, err)
	}
	if got, _ := sourceURL("https://example.org/a.json"); got != "https://example.org/a.json" {
		t.Fatal(got)
	}
}

func TestProfileFixTypesAndRegexSplit(t *testing.T) {
	a := newTestApp(t)
	id := a.wb.ActiveSheetID
	fill(t, a, id, [][]string{
		{"Сумма", "Запись"},
		{"'1 200,50", "Альфа, 12 кг"},
		{"'7", "Бета, 3 кг"},
		{"'01.03.2026", "Гамма"},
		{"'  Альфа  ", ""},
		{"'0012", ""},
	})
	p, err := a.ProfileColumn(id, 0, 0, coord.MaxRows-1, 0)
	if err != nil {
		t.Fatal(err)
	}
	if p.Header != "Сумма" || p.FirstRow != 2 || p.Stats.Text != 5 || p.Stats.NumbersAsText != 2 {
		t.Fatalf("profile %+v", p)
	}

	res, err := a.FixTypes(id, 1, 0, 5, 0)
	if err != nil {
		t.Fatal(err)
	}
	sh, _ := a.wb.SheetByID(id)
	if res.Numbers != 2 || res.Dates != 1 || res.Trimmed != 1 {
		t.Fatalf("fix %+v", res)
	}
	if at(sh, "A2").Num != 1200.5 || at(sh, "A4").Kind != value.KindNumber || at(sh, "A5").Str != "Альфа" || at(sh, "A6").Str != "0012" {
		t.Fatalf("cells %v %v %v %v", at(sh, "A2"), at(sh, "A4"), at(sh, "A5"), at(sh, "A6"))
	}
	if _, err := a.Undo(); err != nil {
		t.Fatal(err)
	}
	if at(sh, "A2").Kind != value.KindString {
		t.Fatal("one undo must restore all cells")
	}

	if _, err := a.RegexSplitColumn(dto.RegexSplitRequest{SheetID: id, Col: 1, R1: 1, R2: 3, Pattern: `,\s*`, Mode: "split"}); err != nil {
		t.Fatal(err)
	}
	if at(sh, "C2").Str != "Альфа" || at(sh, "D2").Str != "12 кг" || at(sh, "B2").Str != "Альфа, 12 кг" || !at(sh, "C4").IsEmpty() {
		t.Fatalf("split %v %v %v", at(sh, "C2"), at(sh, "D2"), at(sh, "C4"))
	}
	if _, err := a.RegexSplitColumn(dto.RegexSplitRequest{SheetID: id, Col: 1, R1: 1, R2: 3, Pattern: `(\d+) кг`, Mode: "extract"}); err != nil {
		t.Fatal(err)
	}
	if v := at(sh, "C3"); v.Kind != value.KindNumber || v.Num != 3 {
		t.Fatalf("extract %v", v)
	}
}

func TestDescriptiveStatsAndRegression(t *testing.T) {
	a := newTestApp(t)
	id := a.wb.ActiveSheetID
	rows := [][]string{{"Price", "Demand"}}
	x := []float64{1, 2, 3, 4, 5}
	y := []float64{2, 4, 5, 4, 5}
	for i := range x {
		rows = append(rows, []string{fmtNum(x[i]), fmtNum(y[i])})
	}
	fill(t, a, id, rows)

	if _, err := a.DescriptiveStats(dto.StatsRequest{SheetID: id, Range: "A1:B6", HasHeader: true}); err != nil {
		t.Fatal(err)
	}
	st := lastSheet(a)
	if at(st, "B1").Str != "Price" || at(st, "B2").Num != 3 || at(st, "C13").Num != 20 || at(st, "B14").Num != 5 {
		t.Fatalf("stats %v %v %v %v", at(st, "B1"), at(st, "B2"), at(st, "C13"), at(st, "B14"))
	}

	if _, err := a.Regression(dto.RegressionRequest{SheetID: id, YRange: "B1:B6", XRange: "A1:A6", HasHeader: true}); err != nil {
		t.Fatal(err)
	}
	rg := lastSheet(a)
	// slope = Sxy/Sxx = 6/10, intercept = 4 − 0.6·3 (computed by definition for these points).
	if math.Abs(at(rg, "B18").Num-0.6) > 1e-9 || math.Abs(at(rg, "B17").Num-2.2) > 1e-9 || at(rg, "A18").Str != "Price" {
		t.Fatalf("coef %v %v %v", at(rg, "B17"), at(rg, "B18"), at(rg, "A18"))
	}
	if p := at(rg, "E18"); p.Kind != value.KindNumber || p.Num <= 0 || p.Num >= 1 {
		t.Fatalf("p-value %+v", p)
	}
	if f := at(rg, "F12"); f.Kind != value.KindNumber || f.Num <= 0 || f.Num >= 1 {
		t.Fatalf("significance F %+v", f)
	}
	// The 95% bounds straddle the coefficient.
	if lo, hi := at(rg, "F18").Num, at(rg, "G18").Num; !(lo < 0.6 && hi > 0.6) {
		t.Fatalf("bounds %v %v", lo, hi)
	}
}

func fmtNum(f float64) string { return strconv.FormatFloat(f, 'f', -1, 64) }

func TestValidationListSourceAndReplace(t *testing.T) {
	a := newTestApp(t)
	sid := a.wb.ActiveSheet().ID
	rng := coord.RangeRef{Start: coord.CellRef{Row: 0, Col: 2}, End: coord.CellRef{Row: 4, Col: 2}}
	if _, err := a.AddValidationRule(sid, analysis.ValidationRule{Range: rng, Kind: analysis.ValList, Formula1: "=$A$1:$A$3", Strict: true}); err != nil {
		t.Fatal(err)
	}
	got, err := a.GetValidationAt(sid, 1, 2)
	if err != nil || got == nil || got.Kind != analysis.ValRange || got.Formula1 != "=A1:A3" {
		t.Fatalf("unexpected rule %+v err=%v", got, err)
	}
	// Same range again replaces instead of stacking.
	if _, err := a.AddValidationRule(sid, analysis.ValidationRule{Range: rng, Kind: analysis.ValWhole, Operator: "equal", Formula1: "1", Strict: true}); err != nil {
		t.Fatal(err)
	}
	if n := len(a.wb.ActiveSheet().Validations); n != 1 {
		t.Fatalf("rules after replace = %d, want 1", n)
	}
	if _, err := a.ClearValidation(sid, 0, 2, 4, 2); err != nil {
		t.Fatal(err)
	}
	if n := len(a.wb.ActiveSheet().Validations); n != 0 {
		t.Fatalf("rules after clear = %d, want 0", n)
	}
}

func TestProtectSheetOptionsAndPassword(t *testing.T) {
	a := newTestApp(t)
	sid := a.wb.ActiveSheetID
	if _, err := a.ProtectSheet(sid, "pw", workbook.SheetProtection{AllowInsertRows: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := a.InsertRows(sid, 0, 1); err != nil {
		t.Errorf("insert rows is allowed: %v", err)
	}
	if _, err := a.DeleteRows(sid, 0, 1); err == nil {
		t.Error("delete rows must be blocked")
	}
	if _, err := a.UnprotectSheet(sid, "bad"); err == nil {
		t.Error("wrong password must fail")
	}
	if _, err := a.UnprotectSheet(sid, "pw"); err != nil {
		t.Errorf("unprotect: %v", err)
	}
	if _, err := a.DeleteRows(sid, 0, 1); err != nil {
		t.Errorf("delete rows after unprotect: %v", err)
	}
}

func TestAutoFillModes(t *testing.T) {
	a := newTestApp(t)
	id := a.wb.ActiveSheetID
	fill(t, a, id, [][]string{{"1"}, {"2"}})
	if _, err := a.AutoFillWithMode(id, 0, 0, 1, 0, 0, 0, 3, 0, "copy"); err != nil {
		t.Fatal(err)
	}
	sh, _ := a.wb.SheetByID(id)
	if got := sh.RawInputAt(coord.CellRef{Row: 2, Col: 0}); got != "1" {
		t.Errorf("copy mode must repeat the source, got %q", got)
	}
	if _, err := a.Undo(); err != nil {
		t.Fatal(err)
	}
	if _, err := a.AutoFillWithMode(id, 0, 0, 1, 0, 0, 0, 3, 0, "series"); err != nil {
		t.Fatal(err)
	}
	if got := sh.RawInputAt(coord.CellRef{Row: 2, Col: 0}); got != "3" {
		t.Errorf("series mode must extend, got %q", got)
	}
	if _, err := a.AutoFillWithMode(id, 0, 0, 1, 0, 0, 0, 3, 0, "bogus"); err == nil {
		t.Error("unknown mode must fail")
	}
}
