package app

import (
	"fmt"
	"os"

	wailsruntime "github.com/wailsapp/wails/v2/pkg/runtime"

	"opengrid/internal/app/dto"
	"opengrid/internal/core/analysis"
	"opengrid/internal/core/command"
	"opengrid/internal/core/coord"
	"opengrid/internal/core/io/bankio"
	"opengrid/internal/core/io/edoio"
	"opengrid/internal/core/style"
	"opengrid/internal/core/templates"
	"opengrid/internal/core/value"
	"opengrid/internal/core/workbook"
)

func (a *App) nextSheetIDLocked() string {
	a.nextID++
	return fmt.Sprintf("sheet-w7-%d", a.nextID)
}

func setCellStyle(sh *workbook.Sheet, ref coord.CellRef, sid uint32) {
	if sid == 0 {
		return
	}
	rec := sh.Grid.GetRecord(ref)
	rec.StyleID = sid
	sh.Grid.SetRecord(ref, rec)
}

func setCellFormula(sh *workbook.Sheet, ref coord.CellRef, formula string, sid uint32) {
	rec := sh.Grid.GetRecord(ref)
	rec.FormulaID = sh.InternFormula(formula)
	if sid != 0 {
		rec.StyleID = sid
	}
	sh.Grid.SetRecord(ref, rec)
}

// --- 7.1 1C Bank Statement Import (1CClientBankExchange) ---

// Import1CBankDialog opens a native file picker for a 1CClientBankExchange .txt file and imports it.
func (a *App) Import1CBankDialog() (dto.BankImportResponse, error) {
	if a.ctx == nil {
		return dto.BankImportResponse{}, fmt.Errorf("app: desktop runtime not initialized")
	}
	path, err := wailsruntime.OpenFileDialog(a.ctx, wailsruntime.OpenDialogOptions{
		DefaultDirectory: a.dialogDir(),
		Title:            "Импорт выписки банка (1CClientBankExchange)",
		Filters: []wailsruntime.FileFilter{
			{DisplayName: "Выписка 1С (*.txt)", Pattern: "*.txt"},
			{DisplayName: "Все файлы (*.*)", Pattern: "*.*"},
		},
	})
	if err != nil || path == "" {
		return dto.BankImportResponse{Mutation: a.GetWorkbookMetaAsMutation()}, err
	}
	return a.Import1CBankFile(path)
}

// Import1CBankFile reads path from disk and imports a 1CClientBankExchange statement into a new sheet.
func (a *App) Import1CBankFile(path string) (dto.BankImportResponse, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return dto.BankImportResponse{}, fmt.Errorf("не удалось открыть файл выписки: %w", err)
	}
	return a.Import1CBankBytes(raw)
}

// Import1CBankBytes parses raw 1CClientBankExchange bytes and inserts a formatted worksheet (one undo step).
func (a *App) Import1CBankBytes(raw []byte) (dto.BankImportResponse, error) {
	st, err := bankio.Parse(raw)
	if err != nil {
		return dto.BankImportResponse{}, err
	}

	a.mu.Lock()
	defer a.mu.Unlock()
	if err := a.checkWorkbookStructureLocked(); err != nil {
		return dto.BankImportResponse{}, err
	}

	name := a.uniqueSheetNameLocked("Выписка 1С")
	sh := workbook.NewSheet(a.nextSheetIDLocked(), name)

	thin := style.BorderSide{Line: style.BorderThin, Color: "#CBD5E1"}
	allThin := style.Borders{Top: thin, Bottom: thin, Left: thin, Right: thin}
	stTitle := a.wb.Styles.Intern(style.Style{Font: style.Font{Bold: true, Size: 13, Color: "#0F172A"}})
	stMeta := a.wb.Styles.Intern(style.Style{Font: style.Font{Bold: true, Color: "#334155"}})
	stHdr := a.wb.Styles.Intern(style.Style{Font: style.Font{Bold: true, Color: "#FFFFFF"}, FillColor: "#1E3A8A", Align: style.Alignment{Horizontal: style.HAlignCenter, WrapText: true}, Borders: allThin})
	stText := a.wb.Styles.Intern(style.Style{Borders: allThin})
	stCode := a.wb.Styles.Intern(style.Style{NumFmt: "@", Borders: allThin})
	stMoney := a.wb.Styles.Intern(style.Style{NumFmt: "#,##0.00", Align: style.Alignment{Horizontal: style.HAlignRight}, Borders: allThin})
	stTotL := a.wb.Styles.Intern(style.Style{Font: style.Font{Bold: true}, FillColor: "#F1F5F9", Borders: allThin})
	stTotM := a.wb.Styles.Intern(style.Style{Font: style.Font{Bold: true}, FillColor: "#F1F5F9", NumFmt: "#,##0.00", Align: style.Alignment{Horizontal: style.HAlignRight}, Borders: allThin})

	widths := []float64{95, 85, 145, 220, 115, 100, 180, 95, 320, 120, 120}
	for c, w := range widths {
		sh.SetColWidth(int32(c), w)
	}

	title := "Банковская выписка (1CClientBankExchange)"
	if st.DateFrom != "" && st.DateTo != "" {
		title = fmt.Sprintf("Выписка банка за %s — %s", st.DateFrom, st.DateTo)
	}
	sh.Grid.SetValue(coord.CellRef{Row: 0, Col: 0}, value.String(title))
	setCellStyle(sh, coord.CellRef{Row: 0, Col: 0}, stTitle)

	headerRow := int32(2)
	if len(st.Accounts) > 0 {
		acc := st.Accounts[0]
		sh.Grid.SetValue(coord.CellRef{Row: 1, Col: 0}, value.String("Счёт:"))
		setCellStyle(sh, coord.CellRef{Row: 1, Col: 0}, stMeta)
		sh.Grid.SetValue(coord.CellRef{Row: 1, Col: 1}, value.String(acc.Account))
		setCellStyle(sh, coord.CellRef{Row: 1, Col: 1}, stCode)
		sh.Grid.SetValue(coord.CellRef{Row: 1, Col: 3}, value.String(fmt.Sprintf("Вх. остаток: %.2f  |  Исх. остаток: %.2f", acc.OpeningBalance, acc.ClosingBalance)))
		setCellStyle(sh, coord.CellRef{Row: 1, Col: 3}, stMeta)
		headerRow = 3
	}

	headers := []string{"Дата", "Номер", "Документ", "Контрагент", "ИНН", "КПП", "Счёт контрагента", "БИК", "Назначение платежа", "Приход, ₽", "Расход, ₽"}
	for c, h := range headers {
		ref := coord.CellRef{Row: headerRow, Col: int32(c)}
		sh.Grid.SetValue(ref, value.String(h))
		setCellStyle(sh, ref, stHdr)
	}

	totalCredit, totalDebit := 0.0, 0.0
	for i, tx := range st.Transactions {
		r := headerRow + 1 + int32(i)
		vals := []struct {
			col int32
			str string
			st  uint32
		}{
			{0, tx.Date, stCode},
			{1, tx.Number, stCode},
			{2, tx.DocType, stText},
			{3, tx.Counterparty, stText},
			{4, tx.INN, stCode},
			{5, tx.KPP, stCode},
			{6, tx.Account, stCode},
			{7, tx.BIK, stCode},
			{8, tx.Purpose, stText},
		}
		for _, cell := range vals {
			ref := coord.CellRef{Row: r, Col: cell.col}
			sh.Grid.SetValue(ref, value.String(cell.str))
			setCellStyle(sh, ref, cell.st)
		}
		cRef := coord.CellRef{Row: r, Col: 9}
		dRef := coord.CellRef{Row: r, Col: 10}
		if tx.Credit != 0 {
			sh.Grid.SetValue(cRef, value.Number(tx.Credit))
			totalCredit += tx.Credit
		}
		setCellStyle(sh, cRef, stMoney)
		if tx.Debit != 0 {
			sh.Grid.SetValue(dRef, value.Number(tx.Debit))
			totalDebit += tx.Debit
		}
		setCellStyle(sh, dRef, stMoney)
	}

	if len(st.Transactions) > 0 {
		totRow := headerRow + 1 + int32(len(st.Transactions))
		firstData1 := headerRow + 2
		lastData1 := headerRow + 1 + int32(len(st.Transactions))
		for c := int32(0); c < 9; c++ {
			setCellStyle(sh, coord.CellRef{Row: totRow, Col: c}, stTotL)
		}
		sh.Grid.SetValue(coord.CellRef{Row: totRow, Col: 3}, value.String("ИТОГО"))
		setCellFormula(sh, coord.CellRef{Row: totRow, Col: 9}, fmt.Sprintf("=SUM(J%d:J%d)", firstData1, lastData1), stTotM)
		setCellFormula(sh, coord.CellRef{Row: totRow, Col: 10}, fmt.Sprintf("=SUM(K%d:K%d)", firstData1, lastData1), stTotM)
		af := coord.RangeRef{
			Start: coord.CellRef{Row: headerRow, Col: 0},
			End:   coord.CellRef{Row: lastData1 - 1, Col: 10},
		}
		sh.AutoFilterRange = &af
	}

	if _, err := a.history.Execute(a.wb, &command.AddPopulatedSheetCommand{
		LabelText: "Импорт выписки 1С",
		Sheet:     sh,
	}); err != nil {
		return dto.BankImportResponse{}, err
	}
	return dto.BankImportResponse{
		Mutation:         a.mutationRespLocked(sh.ID, true),
		SheetID:          sh.ID,
		SheetName:        sh.Name,
		TransactionCount: len(st.Transactions),
		TotalCredit:      totalCredit,
		TotalDebit:       totalDebit,
	}, nil
}

// --- 7.5 EDO XML Import (УПД, Счёт-фактура, Акт) ---

// ImportEDOXMLDialog opens a native file picker for an EDO XML file and imports it.
func (a *App) ImportEDOXMLDialog() (dto.EDOImportResponse, error) {
	if a.ctx == nil {
		return dto.EDOImportResponse{}, fmt.Errorf("app: desktop runtime not initialized")
	}
	path, err := wailsruntime.OpenFileDialog(a.ctx, wailsruntime.OpenDialogOptions{
		DefaultDirectory: a.dialogDir(),
		Title:            "Импорт XML из ЭДО (УПД, счёт-фактура, акт)",
		Filters: []wailsruntime.FileFilter{
			{DisplayName: "XML ЭДО (*.xml)", Pattern: "*.xml"},
			{DisplayName: "Все файлы (*.*)", Pattern: "*.*"},
		},
	})
	if err != nil || path == "" {
		return dto.EDOImportResponse{Mutation: a.GetWorkbookMetaAsMutation()}, err
	}
	return a.ImportEDOXMLFile(path)
}

// ImportEDOXMLFile reads path from disk and imports an EDO XML document into a new worksheet.
func (a *App) ImportEDOXMLFile(path string) (dto.EDOImportResponse, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return dto.EDOImportResponse{}, fmt.Errorf("не удалось открыть XML-файл ЭДО: %w", err)
	}
	return a.ImportEDOXMLBytes(raw)
}

// ImportEDOXMLBytes parses raw EDO XML bytes and creates a formatted worksheet (one undo step).
func (a *App) ImportEDOXMLBytes(raw []byte) (dto.EDOImportResponse, error) {
	doc, err := edoio.Parse(raw)
	if err != nil {
		return dto.EDOImportResponse{}, err
	}

	a.mu.Lock()
	defer a.mu.Unlock()
	if err := a.checkWorkbookStructureLocked(); err != nil {
		return dto.EDOImportResponse{}, err
	}

	baseName := doc.DocKind
	if doc.DocNumber != "" {
		baseName = fmt.Sprintf("%s %s", doc.DocKind, doc.DocNumber)
	}
	name := a.uniqueSheetNameLocked(baseName)
	sh := workbook.NewSheet(a.nextSheetIDLocked(), name)

	thin := style.BorderSide{Line: style.BorderThin, Color: "#CBD5E1"}
	allThin := style.Borders{Top: thin, Bottom: thin, Left: thin, Right: thin}
	stTitle := a.wb.Styles.Intern(style.Style{Font: style.Font{Bold: true, Size: 13, Color: "#0F172A"}})
	stMeta := a.wb.Styles.Intern(style.Style{Font: style.Font{Bold: true, Color: "#334155"}})
	stHdr := a.wb.Styles.Intern(style.Style{Font: style.Font{Bold: true, Color: "#FFFFFF"}, FillColor: "#0F766E", Align: style.Alignment{Horizontal: style.HAlignCenter, WrapText: true}, Borders: allThin})
	stText := a.wb.Styles.Intern(style.Style{Borders: allThin})
	stCode := a.wb.Styles.Intern(style.Style{NumFmt: "@", Borders: allThin})
	stCenter := a.wb.Styles.Intern(style.Style{Align: style.Alignment{Horizontal: style.HAlignCenter}, Borders: allThin})
	stMoney := a.wb.Styles.Intern(style.Style{NumFmt: "#,##0.00", Align: style.Alignment{Horizontal: style.HAlignRight}, Borders: allThin})
	stTotL := a.wb.Styles.Intern(style.Style{Font: style.Font{Bold: true}, FillColor: "#F1F5F9", Borders: allThin})
	stTotM := a.wb.Styles.Intern(style.Style{Font: style.Font{Bold: true}, FillColor: "#F1F5F9", NumFmt: "#,##0.00", Align: style.Alignment{Horizontal: style.HAlignRight}, Borders: allThin})

	for c, w := range []float64{48, 280, 72, 85, 110, 120, 85, 110, 125} {
		sh.SetColWidth(int32(c), w)
	}

	title := doc.DocKind
	if doc.DocNumber != "" {
		title += " № " + doc.DocNumber
	}
	if doc.DocDate != "" {
		title += " от " + doc.DocDate
	}
	sh.Grid.SetValue(coord.CellRef{Row: 0, Col: 0}, value.String(title))
	setCellStyle(sh, coord.CellRef{Row: 0, Col: 0}, stTitle)

	sh.Grid.SetValue(coord.CellRef{Row: 1, Col: 0}, value.String("Продавец:"))
	setCellStyle(sh, coord.CellRef{Row: 1, Col: 0}, stMeta)
	sh.Grid.SetValue(coord.CellRef{Row: 1, Col: 1}, value.String(doc.Seller.Name))
	sh.Grid.SetValue(coord.CellRef{Row: 1, Col: 2}, value.String("ИНН:"))
	setCellStyle(sh, coord.CellRef{Row: 1, Col: 2}, stMeta)
	sh.Grid.SetValue(coord.CellRef{Row: 1, Col: 3}, value.String(doc.Seller.INN))
	setCellStyle(sh, coord.CellRef{Row: 1, Col: 3}, stCode)
	sh.Grid.SetValue(coord.CellRef{Row: 1, Col: 4}, value.String("КПП:"))
	setCellStyle(sh, coord.CellRef{Row: 1, Col: 4}, stMeta)
	sh.Grid.SetValue(coord.CellRef{Row: 1, Col: 5}, value.String(doc.Seller.KPP))
	setCellStyle(sh, coord.CellRef{Row: 1, Col: 5}, stCode)

	sh.Grid.SetValue(coord.CellRef{Row: 2, Col: 0}, value.String("Покупатель:"))
	setCellStyle(sh, coord.CellRef{Row: 2, Col: 0}, stMeta)
	sh.Grid.SetValue(coord.CellRef{Row: 2, Col: 1}, value.String(doc.Buyer.Name))
	sh.Grid.SetValue(coord.CellRef{Row: 2, Col: 2}, value.String("ИНН:"))
	setCellStyle(sh, coord.CellRef{Row: 2, Col: 2}, stMeta)
	sh.Grid.SetValue(coord.CellRef{Row: 2, Col: 3}, value.String(doc.Buyer.INN))
	setCellStyle(sh, coord.CellRef{Row: 2, Col: 3}, stCode)
	sh.Grid.SetValue(coord.CellRef{Row: 2, Col: 4}, value.String("КПП:"))
	setCellStyle(sh, coord.CellRef{Row: 2, Col: 4}, stMeta)
	sh.Grid.SetValue(coord.CellRef{Row: 2, Col: 5}, value.String(doc.Buyer.KPP))
	setCellStyle(sh, coord.CellRef{Row: 2, Col: 5}, stCode)

	headerRow := int32(4)
	headers := []string{"№", "Наименование товара / услуги", "Ед.", "Кол-во", "Цена", "Без НДС", "Ставка НДС", "Сумма НДС", "Всего с НДС"}
	for c, h := range headers {
		ref := coord.CellRef{Row: headerRow, Col: int32(c)}
		sh.Grid.SetValue(ref, value.String(h))
		setCellStyle(sh, ref, stHdr)
	}

	for i, it := range doc.Items {
		r := headerRow + 1 + int32(i)
		sh.Grid.SetValue(coord.CellRef{Row: r, Col: 0}, value.Number(float64(it.LineNo)))
		setCellStyle(sh, coord.CellRef{Row: r, Col: 0}, stCenter)
		sh.Grid.SetValue(coord.CellRef{Row: r, Col: 1}, value.String(it.Name))
		setCellStyle(sh, coord.CellRef{Row: r, Col: 1}, stText)
		sh.Grid.SetValue(coord.CellRef{Row: r, Col: 2}, value.String(it.Unit))
		setCellStyle(sh, coord.CellRef{Row: r, Col: 2}, stCenter)
		sh.Grid.SetValue(coord.CellRef{Row: r, Col: 3}, value.Number(it.Qty))
		setCellStyle(sh, coord.CellRef{Row: r, Col: 3}, stMoney)
		sh.Grid.SetValue(coord.CellRef{Row: r, Col: 4}, value.Number(it.Price))
		setCellStyle(sh, coord.CellRef{Row: r, Col: 4}, stMoney)
		sh.Grid.SetValue(coord.CellRef{Row: r, Col: 5}, value.Number(it.SumNoVAT))
		setCellStyle(sh, coord.CellRef{Row: r, Col: 5}, stMoney)
		sh.Grid.SetValue(coord.CellRef{Row: r, Col: 6}, value.String(it.VATRate))
		setCellStyle(sh, coord.CellRef{Row: r, Col: 6}, stCenter)
		sh.Grid.SetValue(coord.CellRef{Row: r, Col: 7}, value.Number(it.VATSum))
		setCellStyle(sh, coord.CellRef{Row: r, Col: 7}, stMoney)
		sh.Grid.SetValue(coord.CellRef{Row: r, Col: 8}, value.Number(it.SumTotal))
		setCellStyle(sh, coord.CellRef{Row: r, Col: 8}, stMoney)
	}

	if len(doc.Items) > 0 {
		totRow := headerRow + 1 + int32(len(doc.Items))
		first1 := headerRow + 2
		last1 := headerRow + 1 + int32(len(doc.Items))
		for c := int32(0); c <= 8; c++ {
			setCellStyle(sh, coord.CellRef{Row: totRow, Col: c}, stTotL)
		}
		sh.Grid.SetValue(coord.CellRef{Row: totRow, Col: 1}, value.String("ИТОГО"))
		setCellFormula(sh, coord.CellRef{Row: totRow, Col: 5}, fmt.Sprintf("=SUM(F%d:F%d)", first1, last1), stTotM)
		setCellFormula(sh, coord.CellRef{Row: totRow, Col: 7}, fmt.Sprintf("=SUM(H%d:H%d)", first1, last1), stTotM)
		setCellFormula(sh, coord.CellRef{Row: totRow, Col: 8}, fmt.Sprintf("=SUM(I%d:I%d)", first1, last1), stTotM)
	}

	if _, err := a.history.Execute(a.wb, &command.AddPopulatedSheetCommand{
		LabelText: "Импорт XML ЭДО",
		Sheet:     sh,
	}); err != nil {
		return dto.EDOImportResponse{}, err
	}
	return dto.EDOImportResponse{
		Mutation:  a.mutationRespLocked(sh.ID, true),
		SheetID:   sh.ID,
		SheetName: sh.Name,
		DocKind:   doc.DocKind,
		DocNumber: doc.DocNumber,
		ItemCount: len(doc.Items),
		Total:     doc.TotalWithVAT,
	}, nil
}

// --- 7.2 Two-table Reconciliation ("Акт сверки") ---

// ReconcileSheets compares two worksheets and writes a color-coded "Акт сверки" sheet (one undo step).
func (a *App) ReconcileSheets(req dto.ReconcileRequest) (dto.ReconcileResponse, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := a.checkWorkbookStructureLocked(); err != nil {
		return dto.ReconcileResponse{}, err
	}

	res, err := analysis.ReconcileTables(a.wb, analysis.ReconcileSpec{
		LeftSheetID:    req.LeftSheetID,
		RightSheetID:   req.RightSheetID,
		LeftKeyCol:     req.LeftKeyCol,
		RightKeyCol:    req.RightKeyCol,
		LeftDocCol:     req.LeftDocCol,
		RightDocCol:    req.RightDocCol,
		LeftNameCol:    req.LeftNameCol,
		RightNameCol:   req.RightNameCol,
		LeftAmountCol:  req.LeftAmountCol,
		RightAmountCol: req.RightAmountCol,
		FuzzyThreshold: req.FuzzyThreshold,
		Tolerance:      req.Tolerance,
	})
	if err != nil {
		return dto.ReconcileResponse{}, err
	}

	name := a.uniqueSheetNameLocked("Акт сверки")
	sh := workbook.NewSheet(a.nextSheetIDLocked(), name)

	thin := style.BorderSide{Line: style.BorderThin, Color: "#CBD5E1"}
	allThin := style.Borders{Top: thin, Bottom: thin, Left: thin, Right: thin}
	stTitle := a.wb.Styles.Intern(style.Style{Font: style.Font{Bold: true, Size: 13, Color: "#0F172A"}})
	stMeta := a.wb.Styles.Intern(style.Style{Font: style.Font{Bold: true, Color: "#334155"}})
	stHdr := a.wb.Styles.Intern(style.Style{Font: style.Font{Bold: true, Color: "#FFFFFF"}, FillColor: "#1E3A8A", Align: style.Alignment{Horizontal: style.HAlignCenter, WrapText: true}, Borders: allThin})
	stText := a.wb.Styles.Intern(style.Style{Borders: allThin})
	stCode := a.wb.Styles.Intern(style.Style{NumFmt: "@", Borders: allThin})
	stMoney := a.wb.Styles.Intern(style.Style{NumFmt: "#,##0.00", Align: style.Alignment{Horizontal: style.HAlignRight}, Borders: allThin})
	stPct := a.wb.Styles.Intern(style.Style{NumFmt: "0%", Align: style.Alignment{Horizontal: style.HAlignCenter}, Borders: allThin})
	stTotL := a.wb.Styles.Intern(style.Style{Font: style.Font{Bold: true}, FillColor: "#F1F5F9", Borders: allThin})
	stTotM := a.wb.Styles.Intern(style.Style{Font: style.Font{Bold: true}, FillColor: "#F1F5F9", NumFmt: "#,##0.00", Align: style.Alignment{Horizontal: style.HAlignRight}, Borders: allThin})

	stMatch := a.wb.Styles.Intern(style.Style{Font: style.Font{Bold: true, Color: "#15803D"}, FillColor: "#F0FDF4", Borders: allThin})
	stDiff := a.wb.Styles.Intern(style.Style{Font: style.Font{Bold: true, Color: "#B45309"}, FillColor: "#FFFBEB", Borders: allThin})
	stLeft := a.wb.Styles.Intern(style.Style{Font: style.Font{Bold: true, Color: "#B91C1C"}, FillColor: "#FEF2F2", Borders: allThin})
	stRight := a.wb.Styles.Intern(style.Style{Font: style.Font{Bold: true, Color: "#1D4ED8"}, FillColor: "#EFF6FF", Borders: allThin})

	for c, w := range []float64{165, 115, 110, 195, 195, 120, 120, 120, 95} {
		sh.SetColWidth(int32(c), w)
	}

	sh.Grid.SetValue(coord.CellRef{Row: 0, Col: 0}, value.String(fmt.Sprintf("Акт сверки: «%s» ↔ «%s»", res.LeftSheetName, res.RightSheetName)))
	setCellStyle(sh, coord.CellRef{Row: 0, Col: 0}, stTitle)
	sh.Grid.SetValue(coord.CellRef{Row: 1, Col: 0}, value.String(fmt.Sprintf(
		"Совпало: %d  |  Расхождение в сумме: %d  |  Только слева: %d  |  Только справа: %d",
		res.MatchedCount, res.DiffCount, res.LeftOnlyCount, res.RightOnlyCount,
	)))
	setCellStyle(sh, coord.CellRef{Row: 1, Col: 0}, stMeta)

	headerRow := int32(3)
	headers := []string{
		"Статус", "Ключ / ИНН", "Документ",
		"Контрагент (" + res.LeftSheetName + ")",
		"Контрагент (" + res.RightSheetName + ")",
		"Сумма слева", "Сумма справа", "Разница", "Совпадение",
	}
	for c, h := range headers {
		ref := coord.CellRef{Row: headerRow, Col: int32(c)}
		sh.Grid.SetValue(ref, value.String(h))
		setCellStyle(sh, ref, stHdr)
	}

	for i, row := range res.Rows {
		r := headerRow + 1 + int32(i)
		row1 := r + 1
		badgeSt := stMatch
		switch row.Status {
		case analysis.ReconcileDiff:
			badgeSt = stDiff
		case analysis.ReconcileLeftOnly:
			badgeSt = stLeft
		case analysis.ReconcileRightOnly:
			badgeSt = stRight
		}
		sh.Grid.SetValue(coord.CellRef{Row: r, Col: 0}, value.String(string(row.Status)))
		setCellStyle(sh, coord.CellRef{Row: r, Col: 0}, badgeSt)
		sh.Grid.SetValue(coord.CellRef{Row: r, Col: 1}, value.String(row.Key))
		setCellStyle(sh, coord.CellRef{Row: r, Col: 1}, stCode)
		sh.Grid.SetValue(coord.CellRef{Row: r, Col: 2}, value.String(row.DocNo))
		setCellStyle(sh, coord.CellRef{Row: r, Col: 2}, stCode)
		sh.Grid.SetValue(coord.CellRef{Row: r, Col: 3}, value.String(row.LeftName))
		setCellStyle(sh, coord.CellRef{Row: r, Col: 3}, stText)
		sh.Grid.SetValue(coord.CellRef{Row: r, Col: 4}, value.String(row.RightName))
		setCellStyle(sh, coord.CellRef{Row: r, Col: 4}, stText)
		if row.HasLeft {
			sh.Grid.SetValue(coord.CellRef{Row: r, Col: 5}, value.Number(row.LeftAmount))
		}
		setCellStyle(sh, coord.CellRef{Row: r, Col: 5}, stMoney)
		if row.HasRight {
			sh.Grid.SetValue(coord.CellRef{Row: r, Col: 6}, value.Number(row.RightAmount))
		}
		setCellStyle(sh, coord.CellRef{Row: r, Col: 6}, stMoney)
		setCellFormula(sh, coord.CellRef{Row: r, Col: 7}, fmt.Sprintf("=F%d-G%d", row1, row1), stMoney)
		if row.HasLeft && row.HasRight {
			sh.Grid.SetValue(coord.CellRef{Row: r, Col: 8}, value.Number(row.Similarity))
		}
		setCellStyle(sh, coord.CellRef{Row: r, Col: 8}, stPct)
	}

	if len(res.Rows) > 0 {
		totRow := headerRow + 1 + int32(len(res.Rows))
		first1 := headerRow + 2
		last1 := headerRow + 1 + int32(len(res.Rows))
		for c := int32(0); c <= 8; c++ {
			setCellStyle(sh, coord.CellRef{Row: totRow, Col: c}, stTotL)
		}
		sh.Grid.SetValue(coord.CellRef{Row: totRow, Col: 0}, value.String("ИТОГО"))
		setCellFormula(sh, coord.CellRef{Row: totRow, Col: 5}, fmt.Sprintf("=SUM(F%d:F%d)", first1, last1), stTotM)
		setCellFormula(sh, coord.CellRef{Row: totRow, Col: 6}, fmt.Sprintf("=SUM(G%d:G%d)", first1, last1), stTotM)
		setCellFormula(sh, coord.CellRef{Row: totRow, Col: 7}, fmt.Sprintf("=SUM(H%d:H%d)", first1, last1), stTotM)
		af := coord.RangeRef{
			Start: coord.CellRef{Row: headerRow, Col: 0},
			End:   coord.CellRef{Row: last1 - 1, Col: 8},
		}
		sh.AutoFilterRange = &af
	}

	if _, err := a.history.Execute(a.wb, &command.AddPopulatedSheetCommand{
		LabelText: "Акт сверки",
		Sheet:     sh,
	}); err != nil {
		return dto.ReconcileResponse{}, err
	}
	return dto.ReconcileResponse{
		Mutation:       a.mutationRespLocked(sh.ID, true),
		SheetID:        sh.ID,
		SheetName:      sh.Name,
		MatchedCount:   res.MatchedCount,
		DiffCount:      res.DiffCount,
		LeftOnlyCount:  res.LeftOnlyCount,
		RightOnlyCount: res.RightOnlyCount,
		NetDiff:        res.NetDiff,
	}, nil
}

// --- 7.4 Accounting Templates ---

// ListAccountingTemplates returns the catalog of built-in Russian accounting templates.
func (a *App) ListAccountingTemplates() []templates.TemplateInfo {
	out := make([]templates.TemplateInfo, len(templates.Catalog))
	copy(out, templates.Catalog)
	return out
}

// InsertAccountingTemplate adds a new worksheet populated from templateID in one undoable step.
func (a *App) InsertAccountingTemplate(templateID string) (dto.MutationResponse, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := a.checkWorkbookStructureLocked(); err != nil {
		return dto.MutationResponse{}, err
	}
	info, ok := templates.Find(templateID)
	if !ok {
		return dto.MutationResponse{}, fmt.Errorf("шаблон %q не найден", templateID)
	}
	name := a.uniqueSheetNameLocked(info.SheetName)
	sh := workbook.NewSheet(a.nextSheetIDLocked(), name)
	if err := templates.PopulateSheet(a.wb, sh, info.ID); err != nil {
		return dto.MutationResponse{}, err
	}
	if _, err := a.history.Execute(a.wb, &command.AddPopulatedSheetCommand{
		LabelText: "Шаблон: " + info.Name,
		Sheet:     sh,
	}); err != nil {
		return dto.MutationResponse{}, err
	}
	return a.mutationRespLocked(sh.ID, true), nil
}
