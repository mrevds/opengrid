package funcs

import (
	"regexp"

	"opengrid/internal/core/value"
)

func argToMatrix(a Arg) Matrix {
	if a.IsRange {
		return a.Matrix
	}
	return Matrix{Rows: 1, Cols: 1, Data: []value.Value{a.AsScalar()}}
}

func registerExcel365Wave5(r *Registry) {
	// VSTACK(array1, [array2], ...)
	r.RegisterArray("VSTACK", func(_ Context, args []Arg) (Matrix, value.ErrorCode) {
		if len(args) == 0 {
			return Matrix{}, value.ErrValue
		}
		mats := make([]Matrix, len(args))
		totalRows := 0
		maxCols := 0
		for i, a := range args {
			m := argToMatrix(a)
			mats[i] = m
			totalRows += m.Rows
			if m.Cols > maxCols {
				maxCols = m.Cols
			}
		}
		if totalRows == 0 || maxCols == 0 {
			return Matrix{}, value.ErrValue
		}
		out := make([]value.Value, totalRows*maxCols)
		curRow := 0
		for _, m := range mats {
			for r := 0; r < m.Rows; r++ {
				for c := 0; c < maxCols; c++ {
					if c < m.Cols {
						out[(curRow+r)*maxCols+c] = m.At(r, c)
					} else {
						out[(curRow+r)*maxCols+c] = value.Error(value.ErrNA)
					}
				}
			}
			curRow += m.Rows
		}
		return Matrix{Rows: totalRows, Cols: maxCols, Data: out}, value.ErrNone
	})

	// HSTACK(array1, [array2], ...)
	r.RegisterArray("HSTACK", func(_ Context, args []Arg) (Matrix, value.ErrorCode) {
		if len(args) == 0 {
			return Matrix{}, value.ErrValue
		}
		mats := make([]Matrix, len(args))
		maxRows := 0
		totalCols := 0
		for i, a := range args {
			m := argToMatrix(a)
			mats[i] = m
			totalCols += m.Cols
			if m.Rows > maxRows {
				maxRows = m.Rows
			}
		}
		if maxRows == 0 || totalCols == 0 {
			return Matrix{}, value.ErrValue
		}
		out := make([]value.Value, maxRows*totalCols)
		curCol := 0
		for _, m := range mats {
			for r := 0; r < maxRows; r++ {
				for c := 0; c < m.Cols; c++ {
					if r < m.Rows {
						out[r*totalCols+curCol+c] = m.At(r, c)
					} else {
						out[r*totalCols+curCol+c] = value.Error(value.ErrNA)
					}
				}
			}
			curCol += m.Cols
		}
		return Matrix{Rows: maxRows, Cols: totalCols, Data: out}, value.ErrNone
	})

	// TOCOL(array, [ignore]) -> flattens 2D array into 1 column (ignore: 0=none, 1=blanks, 2=errors, 3=both)
	flatten := func(args []Arg, asRow bool) (Matrix, value.ErrorCode) {
		if len(args) < 1 {
			return Matrix{}, value.ErrValue
		}
		m := argToMatrix(args[0])
		ignore := 0
		if len(args) >= 2 && !args[1].Omitted {
			n, errCode := ToNumber(args[1].AsScalar())
			if errCode != value.ErrNone {
				return Matrix{}, errCode
			}
			ignore = int(n)
		}
		out := make([]value.Value, 0, len(m.Data))
		for _, v := range m.Data {
			if (ignore == 1 || ignore == 3) && v.IsEmpty() {
				continue
			}
			if (ignore == 2 || ignore == 3) && v.IsError() {
				continue
			}
			out = append(out, v)
		}
		if len(out) == 0 {
			return Matrix{}, value.ErrValue
		}
		if asRow {
			return Matrix{Rows: 1, Cols: len(out), Data: out}, value.ErrNone
		}
		return Matrix{Rows: len(out), Cols: 1, Data: out}, value.ErrNone
	}
	r.RegisterArray("TOCOL", func(_ Context, args []Arg) (Matrix, value.ErrorCode) { return flatten(args, false) })
	r.RegisterArray("TOROW", func(_ Context, args []Arg) (Matrix, value.ErrorCode) { return flatten(args, true) })

	// TAKE(array, rows, [cols])
	r.RegisterArray("TAKE", func(_ Context, args []Arg) (Matrix, value.ErrorCode) {
		if len(args) < 2 {
			return Matrix{}, value.ErrValue
		}
		m := argToMatrix(args[0])
		rStart, rEnd := 0, m.Rows
		if !args[1].Omitted {
			rn, ec := ToNumber(args[1].AsScalar())
			if ec != value.ErrNone {
				return Matrix{}, ec
			}
			ri := int(rn)
			if ri == 0 {
				return Matrix{}, value.ErrValue
			}
			if ri > 0 {
				rEnd = min(m.Rows, ri)
			} else {
				rStart = max(0, m.Rows+ri)
			}
		}
		cStart, cEnd := 0, m.Cols
		if len(args) >= 3 && !args[2].Omitted {
			cn, ec := ToNumber(args[2].AsScalar())
			if ec != value.ErrNone {
				return Matrix{}, ec
			}
			ci := int(cn)
			if ci == 0 {
				return Matrix{}, value.ErrValue
			}
			if ci > 0 {
				cEnd = min(m.Cols, ci)
			} else {
				cStart = max(0, m.Cols+ci)
			}
		}
		return sliceMatrix(m, rStart, rEnd, cStart, cEnd)
	})

	// DROP(array, rows, [cols])
	r.RegisterArray("DROP", func(_ Context, args []Arg) (Matrix, value.ErrorCode) {
		if len(args) < 2 {
			return Matrix{}, value.ErrValue
		}
		m := argToMatrix(args[0])
		rStart, rEnd := 0, m.Rows
		if !args[1].Omitted {
			rn, ec := ToNumber(args[1].AsScalar())
			if ec != value.ErrNone {
				return Matrix{}, ec
			}
			ri := int(rn)
			if ri > 0 {
				rStart = min(m.Rows, ri)
			} else if ri < 0 {
				rEnd = max(0, m.Rows+ri)
			}
		}
		cStart, cEnd := 0, m.Cols
		if len(args) >= 3 && !args[2].Omitted {
			cn, ec := ToNumber(args[2].AsScalar())
			if ec != value.ErrNone {
				return Matrix{}, ec
			}
			ci := int(cn)
			if ci > 0 {
				cStart = min(m.Cols, ci)
			} else if ci < 0 {
				cEnd = max(0, m.Cols+ci)
			}
		}
		return sliceMatrix(m, rStart, rEnd, cStart, cEnd)
	})

	// CHOOSECOLS(array, col_num1, [col_num2], ...)
	r.RegisterArray("CHOOSECOLS", func(_ Context, args []Arg) (Matrix, value.ErrorCode) {
		if len(args) < 2 {
			return Matrix{}, value.ErrValue
		}
		m := argToMatrix(args[0])
		idxs := make([]int, 0, len(args)-1)
		for _, a := range args[1:] {
			n, ec := ToNumber(a.AsScalar())
			if ec != value.ErrNone {
				return Matrix{}, ec
			}
			ci := int(n)
			if ci == 0 || ci > m.Cols || ci < -m.Cols {
				return Matrix{}, value.ErrValue
			}
			if ci > 0 {
				idxs = append(idxs, ci-1)
			} else {
				idxs = append(idxs, m.Cols+ci)
			}
		}
		out := make([]value.Value, m.Rows*len(idxs))
		for r := 0; r < m.Rows; r++ {
			for j, colIdx := range idxs {
				out[r*len(idxs)+j] = m.At(r, colIdx)
			}
		}
		return Matrix{Rows: m.Rows, Cols: len(idxs), Data: out}, value.ErrNone
	})

	// CHOOSEROWS(array, row_num1, [row_num2], ...)
	r.RegisterArray("CHOOSEROWS", func(_ Context, args []Arg) (Matrix, value.ErrorCode) {
		if len(args) < 2 {
			return Matrix{}, value.ErrValue
		}
		m := argToMatrix(args[0])
		idxs := make([]int, 0, len(args)-1)
		for _, a := range args[1:] {
			n, ec := ToNumber(a.AsScalar())
			if ec != value.ErrNone {
				return Matrix{}, ec
			}
			ri := int(n)
			if ri == 0 || ri > m.Rows || ri < -m.Rows {
				return Matrix{}, value.ErrValue
			}
			if ri > 0 {
				idxs = append(idxs, ri-1)
			} else {
				idxs = append(idxs, m.Rows+ri)
			}
		}
		out := make([]value.Value, len(idxs)*m.Cols)
		for i, rowIdx := range idxs {
			for c := 0; c < m.Cols; c++ {
				out[i*m.Cols+c] = m.At(rowIdx, c)
			}
		}
		return Matrix{Rows: len(idxs), Cols: m.Cols, Data: out}, value.ErrNone
	})

	// REGEXTEST(text, pattern, [case_insensitive])
	r.Register("REGEXTEST", func(_ Context, args []Arg) value.Value {
		if len(args) < 2 {
			return value.Error(value.ErrValue)
		}
		text, e1 := ToString(args[0].AsScalar())
		pat, e2 := ToString(args[1].AsScalar())
		if e1 != value.ErrNone || e2 != value.ErrNone {
			return value.Error(value.ErrValue)
		}
		if len(args) >= 3 && !args[2].Omitted {
			if n, ec := ToNumber(args[2].AsScalar()); ec == value.ErrNone && n != 0 {
				pat = "(?i)" + pat
			}
		}
		re, err := regexp.Compile(pat)
		if err != nil {
			return value.Error(value.ErrValue)
		}
		return value.Bool(re.MatchString(text))
	})

	// REGEXEXTRACT(text, pattern)
	r.Register("REGEXEXTRACT", func(_ Context, args []Arg) value.Value {
		if len(args) < 2 {
			return value.Error(value.ErrValue)
		}
		text, e1 := ToString(args[0].AsScalar())
		pat, e2 := ToString(args[1].AsScalar())
		if e1 != value.ErrNone || e2 != value.ErrNone {
			return value.Error(value.ErrValue)
		}
		re, err := regexp.Compile(pat)
		if err != nil {
			return value.Error(value.ErrValue)
		}
		m := re.FindString(text)
		if m == "" && !re.MatchString(text) {
			return value.Error(value.ErrNA)
		}
		return value.String(m)
	})

	// REGEXREPLACE(text, pattern, replacement)
	r.Register("REGEXREPLACE", func(_ Context, args []Arg) value.Value {
		if len(args) < 3 {
			return value.Error(value.ErrValue)
		}
		text, e1 := ToString(args[0].AsScalar())
		pat, e2 := ToString(args[1].AsScalar())
		repl, e3 := ToString(args[2].AsScalar())
		if e1 != value.ErrNone || e2 != value.ErrNone || e3 != value.ErrNone {
			return value.Error(value.ErrValue)
		}
		re, err := regexp.Compile(pat)
		if err != nil {
			return value.Error(value.ErrValue)
		}
		return value.String(re.ReplaceAllString(text, repl))
	})
}

func sliceMatrix(m Matrix, r1, r2, c1, c2 int) (Matrix, value.ErrorCode) {
	if r1 >= r2 || c1 >= c2 {
		return Matrix{}, value.ErrValue
	}
	rows := r2 - r1
	cols := c2 - c1
	out := make([]value.Value, rows*cols)
	for r := 0; r < rows; r++ {
		for c := 0; c < cols; c++ {
			out[r*cols+c] = m.At(r1+r, c1+c)
		}
	}
	return Matrix{Rows: rows, Cols: cols, Data: out}, value.ErrNone
}
