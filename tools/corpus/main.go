// Command corpus opens real-world .xlsx files, saves them with OpenGrid, reopens the result
// and reports structural differences. It prints counts only, never cell contents.
package main

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"opengrid/internal/core/coord"
	"opengrid/internal/core/io/xlsio"
	"opengrid/internal/core/io/xlsxio"
	"opengrid/internal/core/storage"
	"opengrid/internal/core/value"
	"opengrid/internal/core/workbook"
)

type stats struct {
	sheets, cells, formulas, errs     int64
	charts, images, cf, valid, merges int
}

type coordRef = coord.CellRef

type rec struct {
	ref string
	r   storage.CellRecord
	f   string
	str string
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

func sameVal(a, b rec) bool {
	if a.r.Kind != b.r.Kind {
		return false
	}
	switch a.r.Kind {
	case value.KindNumber:
		d := a.r.Num - b.r.Num
		if d < 0 {
			d = -d
		}
		m := a.r.Num
		if m < 0 {
			m = -m
		}
		return d <= 1e-9*(1+m)
	case value.KindString:
		return a.str == b.str
	case value.KindBool:
		return a.r.Bool == b.r.Bool
	case value.KindError:
		return a.r.Err == b.r.Err
	}
	return true
}

func main() {
	if len(os.Args) < 2 {
		fmt.Println("usage: corpus file...")
		os.Exit(2)
	}
	tmp, _ := os.MkdirTemp("", "ogcorpus")
	defer func() { _ = os.RemoveAll(tmp) }()
	fmt.Println("file\tsize_mb\topen_s\tsave_s\treopen\tsheets\tcells\tformulas\terrcells\tcharts\timages\tcf\tvalid\tmerges\tdiff_cells\tdiff_formulas\tdiff_meta\tpeak_mb\tnote")
	for _, p := range os.Args[1:] {
		runOne(p, tmp)
	}
}

func count(wb *workbook.Workbook) (s stats, vals map[string][]rec) {
	vals = map[string][]rec{}
	for _, sh := range wb.Sheets {
		var list []rec
		sh.Grid.ForEach(func(ref coordRef, r storage.CellRecord) bool {
			if r.Kind == value.KindEmpty && r.FormulaID == 0 {
				return true
			}
			s.cells++
			if r.FormulaID != 0 {
				s.formulas++
			}
			if r.Kind == value.KindError {
				s.errs++
			}
			list = append(list, rec{ref: ref.String(), r: r, f: sh.FormulaByID(r.FormulaID), str: sh.Grid.Strings().Get(r.StrID)})
			return true
		})
		vals[sh.Name] = list
		s.charts += len(sh.Charts)
		s.images += len(sh.Images)
		s.cf += len(sh.CFRules)
		s.valid += len(sh.Validations)
		s.merges += len(sh.Merges)
	}
	s.sheets = int64(len(wb.Sheets))
	return
}

func runOne(p, tmp string) {
	name := filepath.Base(p)
	fi, _ := os.Stat(p)
	mb := float64(fi.Size()) / 1048576
	t0 := time.Now()
	var wb *workbook.Workbook
	var err error
	if strings.EqualFold(filepath.Ext(p), ".xls") {
		wb, err = xlsio.ReadFile(p)
	} else {
		wb, err = xlsxio.ReadFile(p)
	}
	if err != nil {
		fmt.Printf("%s\t%.1f\t-\t-\tOPEN_FAIL\t\t\t\t\t\t\t\t\t\t\t\t\t\t%v\n", name, mb, err)
		return
	}
	openS := time.Since(t0).Seconds()
	s1, v1 := count(wb)
	out := filepath.Join(tmp, "o.xlsx")
	if k := os.Getenv("OG_KEEP"); k != "" {
		out = filepath.Join(k, strings.TrimSuffix(name, filepath.Ext(name))+".xlsx")
	}
	t1 := time.Now()
	if err := xlsxio.WriteFileAtomic(out, wb); err != nil {
		fmt.Printf("%s\t%.1f\t%.1f\tSAVE_FAIL\t\t\t\t\t\t\t\t\t\t\t\t\t\t\t%v\n", name, mb, openS, err)
		return
	}
	saveS := time.Since(t1).Seconds()
	wb2, err := xlsxio.ReadFile(out)
	if err != nil {
		fmt.Printf("%s\t%.1f\t%.1f\t%.1f\tREOPEN_FAIL\t\t\t\t\t\t\t\t\t\t\t\t\t\t%v\n", name, mb, openS, saveS, err)
		return
	}
	s2, v2 := count(wb2)
	dc, df := 0, 0
	for sn, l1 := range v1 {
		l2 := v2[sn]
		m := map[string]rec{}
		for _, x := range l2 {
			m[x.ref] = x
		}
		for _, x := range l1 {
			y, ok := m[x.ref]
			if !ok || !sameVal(x, y) {
				dc++
			}
			if ok && x.f != y.f {
				df++
			}
		}
		if len(l2) != len(l1) {
			dc += abs(len(l2) - len(l1))
		}
	}
	meta := 0
	if s1.sheets != s2.sheets {
		meta++
	}
	if s1.charts != s2.charts {
		meta++
	}
	if s1.images != s2.images {
		meta++
	}
	if s1.cf != s2.cf {
		meta++
	}
	if s1.valid != s2.valid {
		meta++
	}
	if s1.merges != s2.merges {
		meta++
	}
	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)
	fmt.Printf("%s\t%.1f\t%.1f\t%.1f\tok\t%d\t%d\t%d\t%d\t%d\t%d\t%d\t%d\t%d\t%d\t%d\t%d\t%d\t\n",
		name, mb, openS, saveS, s1.sheets, s1.cells, s1.formulas, s1.errs, s1.charts, s1.images, s1.cf, s1.valid, s1.merges, dc, df, meta, ms.HeapSys>>20)
	if meta > 0 {
		fmt.Printf("  meta before/after sheets %d/%d charts %d/%d images %d/%d cf %d/%d valid %d/%d merges %d/%d\n", s1.sheets, s2.sheets, s1.charts, s2.charts, s1.images, s2.images, s1.cf, s2.cf, s1.valid, s2.valid, s1.merges, s2.merges)
	}
}
