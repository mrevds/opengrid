// Package templates generates ready-to-use Russian accounting spreadsheet templates
// with live formulas, number formats, borders, and print layouts.
package templates

import (
	"fmt"

	"opengrid/internal/core/coord"
	"opengrid/internal/core/style"
	"opengrid/internal/core/value"
	"opengrid/internal/core/workbook"
)

// TemplateInfo describes one built-in accounting template for the UI menu.
type TemplateInfo struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Category    string `json:"category"`
	Description string `json:"description"`
	SheetName   string `json:"sheetName"`
}

// Catalog lists all 6 built-in Wave 7 Russian accounting templates.
var Catalog = []TemplateInfo{
	{
		ID:          "advance_report",
		Name:        "Авансовый отчёт (АО-1)",
		Category:    "Бухгалтерия",
		Description: "Учёт подотчётных сумм, итогов расходов, перерасхода и суммы прописью",
		SheetName:   "Авансовый отчёт",
	},
	{
		ID:          "timesheet",
		Name:        "Табель учёта рабочего времени (Т-13)",
		Category:    "Кадры и зарплата",
		Description: "Явки (Я), выходные (В), отпуск (О), больничный (Б), подсчёт дней и часов",
		SheetName:   "Табель Т-13",
	},
	{
		ID:          "vacation_sick",
		Name:        "Расчёт отпускных и больничных",
		Category:    "Кадры и зарплата",
		Description: "Средний дневной заработок (29,3 и 730), НДФЛ 13%, выплата на руки",
		SheetName:   "Отпускные и больничные",
	},
	{
		ID:          "trial_balance",
		Name:        "Оборотно-сальдовая ведомость (ОСВ)",
		Category:    "Бухгалтерия",
		Description: "Сальдо на начало, обороты и сальдо на конец по счетам с контролем баланса Дт=Кт",
		SheetName:   "ОСВ",
	},
	{
		ID:          "depreciation",
		Name:        "График амортизации ОС",
		Category:    "Основные средства",
		Description: "Линейный метод (SLN) и уменьшаемый остаток (DB), накопленная амортизация",
		SheetName:   "Амортизация ОС",
	},
	{
		ID:          "loan_schedule",
		Name:        "График платежей по кредиту",
		Category:    "Финансы",
		Description: "Аннуитетный платёж (PMT), основной долг (PPMT), проценты (IPMT), переплата",
		SheetName:   "График кредита",
	},
}

// Find returns the template descriptor for id.
func Find(id string) (TemplateInfo, bool) {
	for _, t := range Catalog {
		if t.ID == id {
			return t, true
		}
	}
	return TemplateInfo{}, false
}

// PopulateSheet fills sh inside wb with the requested accounting template.
func PopulateSheet(wb *workbook.Workbook, sh *workbook.Sheet, id string) error {
	b := newBuilder(wb, sh)
	switch id {
	case "advance_report":
		b.buildAdvanceReport()
	case "timesheet":
		b.buildTimesheet()
	case "vacation_sick":
		b.buildVacationSick()
	case "trial_balance":
		b.buildTrialBalance()
	case "depreciation":
		b.buildDepreciation()
	case "loan_schedule":
		b.buildLoanSchedule()
	default:
		return fmt.Errorf("неизвестный шаблон %q", id)
	}
	sh.PageSetup.Custom = true
	sh.PageSetup.Landscape = true
	sh.PageSetup.Paper = "A4"
	sh.PageSetup.FitToPage = true
	sh.PageSetup.FitWidth = 1
	sh.PageSetup.PrintGridlines = true
	sh.Touch()
	return nil
}

type tplBuilder struct {
	wb *workbook.Workbook
	sh *workbook.Sheet

	stTitle  uint32
	stSub    uint32
	stHeader uint32
	stText   uint32
	stCenter uint32
	stMoney  uint32
	stInt    uint32
	stPct    uint32
	stTotalL uint32
	stTotalM uint32
	stTotalI uint32
	stInputM uint32
	stInputI uint32
	stInputP uint32
	stAccent uint32
}

func newBuilder(wb *workbook.Workbook, sh *workbook.Sheet) *tplBuilder {
	thin := style.BorderSide{Line: style.BorderThin, Color: "#CBD5E1"}
	allThin := style.Borders{Top: thin, Bottom: thin, Left: thin, Right: thin}
	hdrBorder := style.Borders{
		Top:    style.BorderSide{Line: style.BorderThin, Color: "#1E3A8A"},
		Bottom: style.BorderSide{Line: style.BorderMedium, Color: "#1E3A8A"},
		Left:   thin,
		Right:  thin,
	}
	totBorder := style.Borders{
		Top:    style.BorderSide{Line: style.BorderThin, Color: "#334155"},
		Bottom: style.BorderSide{Line: style.BorderDouble, Color: "#334155"},
		Left:   thin,
		Right:  thin,
	}
	return &tplBuilder{
		wb:       wb,
		sh:       sh,
		stTitle:  wb.Styles.Intern(style.Style{Font: style.Font{Bold: true, Size: 14, Color: "#0F172A"}}),
		stSub:    wb.Styles.Intern(style.Style{Font: style.Font{Bold: true, Size: 11, Color: "#1E3A8A"}}),
		stHeader: wb.Styles.Intern(style.Style{Font: style.Font{Bold: true, Color: "#FFFFFF"}, FillColor: "#1E3A8A", Align: style.Alignment{Horizontal: style.HAlignCenter, WrapText: true}, Borders: hdrBorder}),
		stText:   wb.Styles.Intern(style.Style{Borders: allThin}),
		stCenter: wb.Styles.Intern(style.Style{Align: style.Alignment{Horizontal: style.HAlignCenter}, Borders: allThin}),
		stMoney:  wb.Styles.Intern(style.Style{NumFmt: "#,##0.00", Align: style.Alignment{Horizontal: style.HAlignRight}, Borders: allThin}),
		stInt:    wb.Styles.Intern(style.Style{NumFmt: "#,##0", Align: style.Alignment{Horizontal: style.HAlignRight}, Borders: allThin}),
		stPct:    wb.Styles.Intern(style.Style{NumFmt: "0.0%", Align: style.Alignment{Horizontal: style.HAlignRight}, Borders: allThin}),
		stTotalL: wb.Styles.Intern(style.Style{Font: style.Font{Bold: true}, FillColor: "#F1F5F9", Borders: totBorder}),
		stTotalM: wb.Styles.Intern(style.Style{Font: style.Font{Bold: true}, FillColor: "#F1F5F9", NumFmt: "#,##0.00", Align: style.Alignment{Horizontal: style.HAlignRight}, Borders: totBorder}),
		stTotalI: wb.Styles.Intern(style.Style{Font: style.Font{Bold: true}, FillColor: "#F1F5F9", NumFmt: "#,##0", Align: style.Alignment{Horizontal: style.HAlignRight}, Borders: totBorder}),
		stInputM: wb.Styles.Intern(style.Style{Font: style.Font{Bold: true, Color: "#1D4ED8"}, FillColor: "#EFF6FF", NumFmt: "#,##0.00", Align: style.Alignment{Horizontal: style.HAlignRight}, Borders: allThin}),
		stInputI: wb.Styles.Intern(style.Style{Font: style.Font{Bold: true, Color: "#1D4ED8"}, FillColor: "#EFF6FF", NumFmt: "#,##0", Align: style.Alignment{Horizontal: style.HAlignRight}, Borders: allThin}),
		stInputP: wb.Styles.Intern(style.Style{Font: style.Font{Bold: true, Color: "#1D4ED8"}, FillColor: "#EFF6FF", NumFmt: "0.0%", Align: style.Alignment{Horizontal: style.HAlignRight}, Borders: allThin}),
		stAccent: wb.Styles.Intern(style.Style{Font: style.Font{Bold: true, Color: "#15803D"}, FillColor: "#F0FDF4", Borders: allThin}),
	}
}

func (b *tplBuilder) setStyle(ref coord.CellRef, sid uint32) {
	if sid == 0 {
		return
	}
	rec := b.sh.Grid.GetRecord(ref)
	rec.StyleID = sid
	b.sh.Grid.SetRecord(ref, rec)
}

func (b *tplBuilder) str(r, c int32, s string, sid uint32) {
	ref := coord.CellRef{Row: r, Col: c}
	b.sh.Grid.SetValue(ref, value.String(s))
	b.setStyle(ref, sid)
}

func (b *tplBuilder) num(r, c int32, n float64, sid uint32) {
	ref := coord.CellRef{Row: r, Col: c}
	b.sh.Grid.SetValue(ref, value.Number(n))
	b.setStyle(ref, sid)
}

func (b *tplBuilder) fml(r, c int32, f string, sid uint32) {
	ref := coord.CellRef{Row: r, Col: c}
	rec := b.sh.Grid.GetRecord(ref)
	rec.FormulaID = b.sh.InternFormula(f)
	if sid != 0 {
		rec.StyleID = sid
	}
	b.sh.Grid.SetRecord(ref, rec)
}

func (b *tplBuilder) widths(ws ...float64) {
	for i, w := range ws {
		b.sh.SetColWidth(int32(i), w)
	}
}

// 1. Авансовый отчёт (АО-1)
func (b *tplBuilder) buildAdvanceReport() {
	b.widths(50, 110, 110, 260, 115, 115, 125)
	b.str(0, 0, "АВАНСОВЫЙ ОТЧЁТ № 1 (форма АО-1)", b.stTitle)
	b.str(1, 0, "Организация:", b.stSub)
	b.str(1, 1, `ООО "Пример"`, b.stText)
	b.str(2, 0, "Подотчётное лицо:", b.stSub)
	b.str(2, 1, "Иванов Иван Иванович", b.stText)
	b.str(2, 4, "Выдан аванс, ₽:", b.stSub)
	b.num(2, 6, 25000, b.stInputM)

	headers := []string{"№", "Дата док.", "№ документа", "Наименование расхода", "Без НДС, ₽", "НДС, ₽", "Всего, ₽"}
	for c, h := range headers {
		b.str(4, int32(c), h, b.stHeader)
	}
	items := []struct {
		date, doc, name string
		noVat, vat      float64
	}{
		{"05.11.2026", "Бил-104", "Авиабилет Москва — Казань", 11500, 1150},
		{"06.11.2026", "Чек-882", "Проживание в гостинице (2 сут.)", 8400, 0},
		{"07.11.2026", "Квит-19", "Такси до аэропорта", 1450, 0},
		{"07.11.2026", "СЧ-55", "Суточные (3 дня)", 2100, 0},
	}
	for i, it := range items {
		r := int32(5 + i)
		b.num(r, 0, float64(i+1), b.stCenter)
		b.str(r, 1, it.date, b.stCenter)
		b.str(r, 2, it.doc, b.stCenter)
		b.str(r, 3, it.name, b.stText)
		b.num(r, 4, it.noVat, b.stMoney)
		b.num(r, 5, it.vat, b.stMoney)
		b.fml(r, 6, fmt.Sprintf("=E%d+F%d", r+1, r+1), b.stMoney)
	}
	b.str(9, 0, "", b.stTotalL)
	b.str(9, 1, "", b.stTotalL)
	b.str(9, 2, "", b.stTotalL)
	b.str(9, 3, "Итого израсходовано", b.stTotalL)
	b.fml(9, 4, "=SUM(E6:E9)", b.stTotalM)
	b.fml(9, 5, "=SUM(F6:F9)", b.stTotalM)
	b.fml(9, 6, "=SUM(G6:G9)", b.stTotalM)

	b.str(11, 3, "Остаток (+) / Перерасход (−), ₽:", b.stSub)
	b.fml(11, 6, "=G3-G10", b.stTotalM)
	b.str(12, 3, "Статус расчёта:", b.stSub)
	b.fml(12, 6, `=IF(G12>0,"Вернуть в кассу",IF(G12<0,"Возместить сотруднику","Расчёт закрыт"))`, b.stAccent)
	b.str(13, 0, "Сумма прописью:", b.stSub)
	b.fml(13, 1, `=СУММАПРОПИСЬЮ(G10,"RUB")`, b.stText)
}

// 2. Табель учёта рабочего времени (Т-13)
func (b *tplBuilder) buildTimesheet() {
	ws := []float64{45, 200, 120}
	for i := 0; i < 15; i++ {
		ws = append(ws, 36)
	}
	ws = append(ws, 65, 65, 65, 75)
	b.widths(ws...)

	b.str(0, 0, "ТАБЕЛЬ УЧЁТА РАБОЧЕГО ВРЕМЕНИ (форма Т-13) — 1-я половина месяца", b.stTitle)
	b.str(1, 0, "Обозначения: Я — явка (8 ч), В — выходной, О — отпуск, Б — больничный", b.stText)

	b.str(3, 0, "№", b.stHeader)
	b.str(3, 1, "ФИО сотрудника", b.stHeader)
	b.str(3, 2, "Должность", b.stHeader)
	for d := 1; d <= 15; d++ {
		b.num(3, int32(2+d), float64(d), b.stHeader)
	}
	b.str(3, 18, "Явки", b.stHeader)
	b.str(3, 19, "Отпуск", b.stHeader)
	b.str(3, 20, "Больн.", b.stHeader)
	b.str(3, 21, "Часов", b.stHeader)

	staff := []struct {
		name, role string
		marks      []string
	}{
		{"Иванов И. И.", "Гл. бухгалтер", []string{"Я", "Я", "Я", "Я", "Я", "В", "В", "Я", "Я", "Я", "Я", "Я", "В", "В", "Я"}},
		{"Петрова А. С.", "Бухгалтер", []string{"Я", "Я", "Я", "О", "О", "В", "В", "О", "О", "О", "Я", "Я", "В", "В", "Я"}},
		{"Сидоров К. В.", "Экономист", []string{"Я", "Я", "Б", "Б", "Б", "В", "В", "Я", "Я", "Я", "Я", "Я", "В", "В", "Я"}},
		{"Смирнова Е. Д.", "Кассир", []string{"Я", "Я", "Я", "Я", "Я", "В", "В", "Я", "Я", "Я", "Я", "Я", "В", "В", "Я"}},
	}
	for i, s := range staff {
		r := int32(4 + i)
		b.num(r, 0, float64(i+1), b.stCenter)
		b.str(r, 1, s.name, b.stText)
		b.str(r, 2, s.role, b.stText)
		for d, m := range s.marks {
			b.str(r, int32(3+d), m, b.stCenter)
		}
		row1 := r + 1
		b.fml(r, 18, fmt.Sprintf(`=COUNTIF(D%d:R%d,"Я")`, row1, row1), b.stInt)
		b.fml(r, 19, fmt.Sprintf(`=COUNTIF(D%d:R%d,"О")`, row1, row1), b.stInt)
		b.fml(r, 20, fmt.Sprintf(`=COUNTIF(D%d:R%d,"Б")`, row1, row1), b.stInt)
		b.fml(r, 21, fmt.Sprintf("=S%d*8", row1), b.stInt)
	}
	b.str(8, 1, "Итого по отделу", b.stTotalL)
	b.fml(8, 18, "=SUM(S5:S8)", b.stTotalI)
	b.fml(8, 19, "=SUM(T5:T8)", b.stTotalI)
	b.fml(8, 20, "=SUM(U5:U8)", b.stTotalI)
	b.fml(8, 21, "=SUM(V5:V8)", b.stTotalI)
}

// 3. Расчёт отпускных и больничных
func (b *tplBuilder) buildVacationSick() {
	b.widths(290, 140, 260)
	b.str(0, 0, "РАСЧЁТ ОТПУСКНЫХ И БОЛЬНИЧНЫХ", b.stTitle)

	// Block 1: Vacation
	b.str(2, 0, "1. Расчёт отпускных (ст. 139 ТК РФ)", b.stSub)
	b.str(3, 0, "Показатель", b.stHeader)
	b.str(3, 1, "Значение", b.stHeader)
	b.str(3, 2, "Пояснение", b.stHeader)

	b.str(4, 0, "Заработок за 12 месяцев, ₽", b.stText)
	b.num(4, 1, 960000, b.stInputM)
	b.str(4, 2, "База расчётного периода", b.stText)

	b.str(5, 0, "Полностью отработанных месяцев", b.stText)
	b.num(5, 1, 12, b.stInputI)
	b.str(5, 2, "Коэффициент 29,3 дня/мес.", b.stText)

	b.str(6, 0, "Календарных дней отпуска", b.stText)
	b.num(6, 1, 14, b.stInputI)
	b.str(6, 2, "По заявлению сотрудника", b.stText)

	b.str(7, 0, "Средний дневной заработок (СДЗ), ₽", b.stText)
	b.fml(7, 1, "=ROUND(B5/(B6*29.3),2)", b.stMoney)
	b.str(7, 2, "Заработок / (Месяцев × 29,3)", b.stText)

	b.str(8, 0, "Начислено отпускных, ₽", b.stTotalL)
	b.fml(8, 1, "=ROUND(B8*B7,2)", b.stTotalM)
	b.str(8, 2, "СДЗ × Дни отпуска", b.stTotalL)

	b.str(9, 0, "НДФЛ (13%), ₽", b.stText)
	b.fml(9, 1, "=ROUND(B9*0.13,0)", b.stMoney)
	b.str(9, 2, "Округляется до целых рублей", b.stText)

	b.str(10, 0, "К выплате на руки, ₽", b.stAccent)
	b.fml(10, 1, "=B9-B10", b.stTotalM)
	b.str(10, 2, "Начислено − НДФЛ", b.stAccent)

	// Block 2: Sick leave
	b.str(12, 0, "2. Расчёт пособия по временной нетрудоспособности (255-ФЗ)", b.stSub)
	b.str(13, 0, "Показатель", b.stHeader)
	b.str(13, 1, "Значение", b.stHeader)
	b.str(13, 2, "Пояснение", b.stHeader)

	b.str(14, 0, "Заработок за 2 предыдущих года, ₽", b.stText)
	b.num(14, 1, 1600000, b.stInputM)
	b.str(14, 2, "Не выше предельной базы", b.stText)

	b.str(15, 0, "Коэффициент страхового стажа", b.stText)
	b.num(15, 1, 0.8, b.stInputP)
	b.str(15, 2, "60% (<5 лет), 80% (5–8), 100% (≥8)", b.stText)

	b.str(16, 0, "Дней больничного всего", b.stText)
	b.num(16, 1, 7, b.stInputI)
	b.str(16, 2, "Первые 3 дня — работодатель", b.stText)

	b.str(17, 0, "СДЗ (делитель 730), ₽", b.stText)
	b.fml(17, 1, "=ROUND(B15/730,2)", b.stMoney)
	b.str(17, 2, "Заработок / 730", b.stText)

	b.str(18, 0, "За счёт работодателя (3 дня), ₽", b.stText)
	b.fml(18, 1, "=ROUND(B18*B16*MIN(3,B17),2)", b.stMoney)
	b.str(18, 2, "Оплачивает организация", b.stText)

	b.str(19, 0, "За счёт СФР (с 4-го дня), ₽", b.stText)
	b.fml(19, 1, "=ROUND(B18*B16*MAX(0,B17-3),2)", b.stMoney)
	b.str(19, 2, "Прямая выплата СФР", b.stText)

	b.str(20, 0, "Итого начислено пособия, ₽", b.stTotalL)
	b.fml(20, 1, "=B19+B20", b.stTotalM)
	b.str(20, 2, "Работодатель + СФР", b.stTotalL)

	b.str(21, 0, "НДФЛ (13%), ₽", b.stText)
	b.fml(21, 1, "=ROUND(B21*0.13,0)", b.stMoney)
	b.str(21, 2, "Удерживается с пособия", b.stText)

	b.str(22, 0, "К выплате на руки, ₽", b.stAccent)
	b.fml(22, 1, "=B21-B22", b.stTotalM)
	b.str(22, 2, "Итого − НДФЛ", b.stAccent)
}

// 4. Оборотно-сальдовая ведомость (ОСВ)
func (b *tplBuilder) buildTrialBalance() {
	b.widths(65, 220, 115, 115, 115, 115, 115, 115)
	b.str(0, 0, "ОБОРОТНО-САЛЬДОВАЯ ВЕДОМОСТЬ (ОСВ)", b.stTitle)

	headers := []string{"Счёт", "Наименование счёта", "Сальдо нач. Дт", "Сальдо нач. Кт", "Оборот Дт", "Оборот Кт", "Сальдо кон. Дт", "Сальдо кон. Кт"}
	for c, h := range headers {
		b.str(2, int32(c), h, b.stHeader)
	}
	accounts := []struct {
		code, name         string
		bDt, bKt, tDt, tKt float64
	}{
		{"01", "Основные средства", 500000, 0, 0, 0},
		{"10", "Материалы", 120000, 0, 80000, 60000},
		{"41", "Товары", 250000, 0, 150000, 180000},
		{"50", "Касса", 30000, 0, 20000, 15000},
		{"51", "Расчётные счета", 400000, 0, 320000, 210000},
		{"60", "Расчёты с поставщиками", 0, 180000, 210000, 230000},
		{"62", "Расчёты с покупателями", 150000, 0, 350000, 320000},
		{"68", "Расчёты по налогам и сборам", 0, 90000, 40000, 55000},
		{"70", "Расчёты по оплате труда", 0, 130000, 130000, 140000},
		{"80", "Уставный капитал", 0, 1000000, 0, 0},
		{"90", "Продажи", 0, 0, 240000, 350000},
		{"99", "Прибыли и убытки", 0, 50000, 20000, 0},
	}
	for i, acc := range accounts {
		r := int32(3 + i)
		row1 := r + 1
		b.str(r, 0, acc.code, b.stCenter)
		b.str(r, 1, acc.name, b.stText)
		b.num(r, 2, acc.bDt, b.stMoney)
		b.num(r, 3, acc.bKt, b.stMoney)
		b.num(r, 4, acc.tDt, b.stMoney)
		b.num(r, 5, acc.tKt, b.stMoney)
		b.fml(r, 6, fmt.Sprintf("=MAX(0,C%d-D%d+E%d-F%d)", row1, row1, row1, row1), b.stMoney)
		b.fml(r, 7, fmt.Sprintf("=MAX(0,D%d-C%d+F%d-E%d)", row1, row1, row1, row1), b.stMoney)
	}
	totRow := int32(3 + len(accounts))
	b.str(totRow, 0, "", b.stTotalL)
	b.str(totRow, 1, "ИТОГО", b.stTotalL)
	for c := int32(2); c <= 7; c++ {
		col := coord.ColToName(c)
		b.fml(totRow, c, fmt.Sprintf("=SUM(%s4:%s%d)", col, col, totRow), b.stTotalM)
	}
	chkRow := totRow + 2
	b.str(chkRow, 1, "Контроль равенства Дт = Кт:", b.stSub)
	r1 := totRow + 1
	b.fml(chkRow, 2, fmt.Sprintf(`=IF(AND(ABS(C%d-D%d)<0.01,ABS(E%d-F%d)<0.01,ABS(G%d-H%d)<0.01),"Баланс сходится","Расхождение!")`, r1, r1, r1, r1, r1, r1), b.stAccent)
}

// 5. График амортизации ОС
func (b *tplBuilder) buildDepreciation() {
	b.widths(70, 140, 140, 150, 145, 145)
	b.str(0, 0, "ГРАФИК АМОРТИЗАЦИИ ОСНОВНОГО СРЕДСТВА", b.stTitle)
	b.str(1, 0, "Объект ОС:", b.stSub)
	b.str(1, 1, "Серверное оборудование", b.stText)
	b.str(2, 0, "Первоначальная стоимость, ₽:", b.stText)
	b.num(2, 1, 600000, b.stInputM)
	b.str(3, 0, "Ликвидационная стоимость, ₽:", b.stText)
	b.num(3, 1, 60000, b.stInputM)
	b.str(4, 0, "Срок службы (месяцев):", b.stText)
	b.num(4, 1, 36, b.stInputI)

	headers := []string{"Месяц", "Линейная (SLN), ₽", "Накоплено (SLN), ₽", "Остаточная (SLN), ₽", "Уменьш. ост. (DB), ₽", "Остаточная (DB), ₽"}
	for c, h := range headers {
		b.str(6, int32(c), h, b.stHeader)
	}
	for m := 1; m <= 12; m++ {
		r := int32(6 + m)
		row1 := r + 1
		b.num(r, 0, float64(m), b.stCenter)
		b.fml(r, 1, "=ROUND(SLN($B$3,$B$4,$B$5),2)", b.stMoney)
		if m == 1 {
			b.fml(r, 2, fmt.Sprintf("=B%d", row1), b.stMoney)
			b.fml(r, 3, fmt.Sprintf("=$B$3-C%d", row1), b.stMoney)
			b.fml(r, 4, fmt.Sprintf("=ROUND(DB($B$3,$B$4,$B$5,A%d),2)", row1), b.stMoney)
			b.fml(r, 5, fmt.Sprintf("=$B$3-E%d", row1), b.stMoney)
		} else {
			b.fml(r, 2, fmt.Sprintf("=C%d+B%d", row1-1, row1), b.stMoney)
			b.fml(r, 3, fmt.Sprintf("=$B$3-C%d", row1), b.stMoney)
			b.fml(r, 4, fmt.Sprintf("=ROUND(DB($B$3,$B$4,$B$5,A%d),2)", row1), b.stMoney)
			b.fml(r, 5, fmt.Sprintf("=F%d-E%d", row1-1, row1), b.stMoney)
		}
	}
	b.str(19, 0, "Итого (12 м.)", b.stTotalL)
	b.fml(19, 1, "=SUM(B8:B19)", b.stTotalM)
	b.fml(19, 2, "=C19", b.stTotalM)
	b.fml(19, 3, "=D19", b.stTotalM)
	b.fml(19, 4, "=SUM(E8:E19)", b.stTotalM)
	b.fml(19, 5, "=F19", b.stTotalM)
}

// 6. График платежей по кредиту
func (b *tplBuilder) buildLoanSchedule() {
	b.widths(75, 135, 135, 135, 145)
	b.str(0, 0, "ГРАФИК АННУИТЕТНЫХ ПЛАТЕЖЕЙ ПО КРЕДИТУ", b.stTitle)

	b.str(2, 0, "Сумма кредита, ₽:", b.stText)
	b.num(2, 1, 1200000, b.stInputM)
	b.str(3, 0, "Годовая ставка:", b.stText)
	b.num(3, 1, 0.18, b.stInputP)
	b.str(4, 0, "Срок (месяцев):", b.stText)
	b.num(4, 1, 12, b.stInputI)
	b.str(2, 3, "Ежемесячный платёж:", b.stSub)
	b.fml(2, 4, "=ROUND(-PMT(B4/12,B5,B3),2)", b.stTotalM)
	b.str(3, 3, "Общая переплата:", b.stSub)
	b.fml(3, 4, "=D20", b.stTotalM)

	headers := []string{"Месяц", "Платёж всего, ₽", "Основной долг, ₽", "Проценты, ₽", "Остаток долга, ₽"}
	for c, h := range headers {
		b.str(6, int32(c), h, b.stHeader)
	}
	for m := 1; m <= 12; m++ {
		r := int32(6 + m)
		row1 := r + 1
		b.num(r, 0, float64(m), b.stCenter)
		b.fml(r, 1, "=ROUND(-PMT($B$4/12,$B$5,$B$3),2)", b.stMoney)
		b.fml(r, 2, fmt.Sprintf("=ROUND(-PPMT($B$4/12,A%d,$B$5,$B$3),2)", row1), b.stMoney)
		b.fml(r, 3, fmt.Sprintf("=ROUND(-IPMT($B$4/12,A%d,$B$5,$B$3),2)", row1), b.stMoney)
		if m == 1 {
			b.fml(r, 4, fmt.Sprintf("=MAX(0,$B$3-C%d)", row1), b.stMoney)
		} else {
			b.fml(r, 4, fmt.Sprintf("=MAX(0,E%d-C%d)", row1-1, row1), b.stMoney)
		}
	}
	b.str(19, 0, "ИТОГО", b.stTotalL)
	b.fml(19, 1, "=SUM(B8:B19)", b.stTotalM)
	b.fml(19, 2, "=SUM(C8:C19)", b.stTotalM)
	b.fml(19, 3, "=SUM(D8:D19)", b.stTotalM)
	b.fml(19, 4, "=E19", b.stTotalM)
}
