package funcs

import "strings"

// ruToEnAliases maps Russian Excel function names to canonical English Excel names.
// This allows Russian-speaking office users to write =СУММ(), =ВПР(), =ЕСЛИ() seamlessly.
var ruToEnAliases = map[string]string{
	// Math & Aggregates
	"СУММ":                "SUM",
	"СУММЕСЛИ":            "SUMIF",
	"СУММЕСЛИМН":          "SUMIFS",
	"СУММПРОИЗВ":          "SUMPRODUCT",
	"СУММКВ":              "SUMSQ",
	"ПРОИЗВЕД":            "PRODUCT",
	"ПРОМЕЖУТОЧНЫЕ.ИТОГИ": "SUBTOTAL",
	"АГРЕГАТ":             "AGGREGATE",
	"ABS":                 "ABS",
	"КОРЕНЬ":              "SQRT",
	"ЗНАК":                "SIGN",
	"ЦЕЛОЕ":               "INT",
	"ОТБР":                "TRUNC",
	"ОКРУГЛ":              "ROUND",
	"ОКРУГЛВВЕРХ":         "ROUNDUP",
	"ОКРУГЛВНИЗ":          "ROUNDDOWN",
	"ОКРУГЛТ":             "MROUND",
	"ОСТАТ":               "MOD",
	"СТЕПЕНЬ":             "POWER",
	"ПИ":                  "PI",
	"СЛЧИС":               "RAND",
	"СЛУЧМЕЖДУ":           "RANDBETWEEN",
	"СЛУЧМАССИВ":          "RANDARRAY",
	"ФАКТР":               "FACT",
	"НОД":                 "GCD",
	"НОК":                 "LCM",

	// Stats
	"СРЗНАЧ":         "AVERAGE",
	"СРЗНАЧЕСЛИ":     "AVERAGEIF",
	"СРЗНАЧЕСЛИМН":   "AVERAGEIFS",
	"СЧЁТ":           "COUNT",
	"СЧЕТ":           "COUNT",
	"СЧЁТЗ":          "COUNTA",
	"СЧЕТЗ":          "COUNTA",
	"СЧИТАТЬПУСТОТЫ": "COUNTBLANK",
	"СЧЁТЕСЛИ":       "COUNTIF",
	"СЧЕТЕСЛИ":       "COUNTIF",
	"СЧЁТЕСЛИМН":     "COUNTIFS",
	"СЧЕТЕСЛИМН":     "COUNTIFS",
	"МИН":            "MIN",
	"МИНЕСЛИ":        "MINIFS",
	"МАКС":           "MAX",
	"МАКСЕСЛИ":       "MAXIFS",
	"МЕДИАНА":        "MEDIAN",
	"МОДА":           "MODE",
	"НАИБОЛЬШИЙ":     "LARGE",
	"НАИМЕНЬШИЙ":     "SMALL",
	"РАНГ":           "RANK",
	"ПЕРСЕНТИЛЬ":     "PERCENTILE",
	"КВАРТИЛЬ":       "QUARTILE",
	"КОРРЕЛ":         "CORREL",
	"СТАНДОТКЛОН":    "STDEV.S",
	"ДИСП":           "VAR.S",
	"ПРЕДСКАЗ":       "FORECAST.LINEAR",
	"НАКЛОН":         "SLOPE",
	"ОТРЕЗОК":        "INTERCEPT",

	// Logic
	"ЕСЛИ":       "IF",
	"ЕСЛИМН":     "IFS",
	"ЕСЛИОШИБКА": "IFERROR",
	"ЕСНД":       "IFNA",
	"ПЕРЕКЛЮЧ":   "SWITCH",
	"И":          "AND",
	"ИЛИ":        "OR",
	"НЕ":         "NOT",
	"ИСКЛИЛИ":    "XOR",
	"ИСТИНА":     "TRUE",
	"ЛОЖЬ":       "FALSE",

	// Lookup & Dynamic Arrays
	"ВПР":            "VLOOKUP",
	"ГПР":            "HLOOKUP",
	"ПРОСМОТР":       "LOOKUP",
	"ПРОСМОТРX":      "XLOOKUP",
	"ПРОСМОТРХ":      "XLOOKUP",
	"ПОИСКПОЗ":       "MATCH",
	"ПОИСКПОЗX":      "XMATCH",
	"ПОИСКПОЗХ":      "XMATCH",
	"ИНДЕКС":         "INDEX",
	"ВЫБОР":          "CHOOSE",
	"СМЕЩ":           "OFFSET",
	"ДВССЫЛ":         "INDIRECT",
	"АДРЕС":          "ADDRESS",
	"ГИПЕРССЫЛКА":    "HYPERLINK",
	"СТРОКА":         "ROW",
	"СТОЛБЕЦ":        "COLUMN",
	"ЧСТРОК":         "ROWS",
	"ЧИСЛСТОЛБ":      "COLUMNS",
	"ТРАНСП":         "TRANSPOSE",
	"ФИЛЬТР":         "FILTER",
	"УНИК":           "UNIQUE",
	"СОРТ":           "SORT",
	"СОРТПО":         "SORTBY",
	"ПОСЛЕД":         "SEQUENCE",
	"ВСТОЛБИК":       "VSTACK",
	"ГСТОЛБИК":       "HSTACK",
	"ВЗЯТЬ":          "TAKE",
	"СБРОСИТЬ":       "DROP",
	"РАЗДЕЛИТЬТЕКСТ": "TEXTSPLIT",
	"ПУСТЬ":          "LET",
	"ЛЯМБДА":         "LAMBDA",

	// Text
	"ДЛСТР":      "LEN",
	"ЛЕВСИМВ":    "LEFT",
	"ПРАВСИМВ":   "RIGHT",
	"ПСТР":       "MID",
	"СЖПРОБЕЛЫ":  "TRIM",
	"СТРОЧН":     "LOWER",
	"ПРОПИСН":    "UPPER",
	"ПРОПНАЧ":    "PROPER",
	"СЦЕП":       "CONCAT",
	"СЦЕПИТЬ":    "CONCATENATE",
	"ОБЪЕДИНИТЬ": "TEXTJOIN",
	"НАЙТИ":      "FIND",
	"ПОИСК":      "SEARCH",
	"ПОДСТАВИТЬ": "SUBSTITUTE",
	"ЗАМЕНИТЬ":   "REPLACE",
	"ПОВТОР":     "REPT",
	"ЗНАЧЕН":     "VALUE",
	"ТЕКСТ":      "TEXT",
	"СОВПАД":     "EXACT",
	"СИМВОЛ":     "CHAR",
	"КОДСИМВ":    "CODE",
	"ПЕЧСИМВ":    "CLEAN",
	"ТЕКСТДО":    "TEXTBEFORE",
	"ТЕКСТПОСЛЕ": "TEXTAFTER",

	// Date & Time
	"ДАТА":       "DATE",
	"ВРЕМЯ":      "TIME",
	"ТДАТА":      "NOW",
	"СЕГОДНЯ":    "TODAY",
	"ГОД":        "YEAR",
	"МЕСЯЦ":      "MONTH",
	"ДЕНЬ":       "DAY",
	"ЧАС":        "HOUR",
	"МИНУТЫ":     "MINUTE",
	"СЕКУНДЫ":    "SECOND",
	"ДЕНЬНЕД":    "WEEKDAY",
	"НОМНЕДЕЛИ":  "WEEKNUM",
	"ДНИ":        "DAYS",
	"РАЗНДАТ":    "DATEDIF",
	"ДАТАМЕС":    "EDATE",
	"КОНМЕСЯЦА":  "EOMONTH",
	"РАБДЕНЬ":    "WORKDAY",
	"ЧИСТРАБДНИ": "NETWORKDAYS",
	"ДАТАЗНАЧ":   "DATEVALUE",
	"ДОЛЯГОДА":   "YEARFRAC",

	// Financial
	"ПЛТ":       "PMT",
	"БС":        "FV",
	"ПС":        "PV",
	"ЧПС":       "NPV",
	"ЧИСТНЗ":    "XNPV",
	"ВСД":       "IRR",
	"ЧИСТВНДОХ": "XIRR",
	"СТАВКА":    "RATE",
	"КПЕР":      "NPER",
	"ПРПЛТ":     "IPMT",
	"ОСПЛТ":     "PPMT",
	"АПЛ":       "SLN",

	// Info
	"ЕПУСТО":   "ISBLANK",
	"ЕЧИСЛО":   "ISNUMBER",
	"ЕТЕКСТ":   "ISTEXT",
	"ЕЛОГИЧ":   "ISLOGICAL",
	"ЕОШИБКА":  "ISERROR",
	"ЕНД":      "ISNA",
	"ЕФОРМУЛА": "ISFORMULA",
	"Ф.ТЕКСТ":  "FORMULATEXT",
	"ТИП":      "TYPE",
	"Ч":        "N",
}

// xlfnFuncs lists modern Excel functions requiring the _xlfn. OOXML prefix in .xlsx files.
var xlfnFuncs = map[string]string{
	"XLOOKUP":      "_xlfn.XLOOKUP",
	"XMATCH":       "_xlfn.XMATCH",
	"IFS":          "_xlfn.IFS",
	"SWITCH":       "_xlfn.SWITCH",
	"MAXIFS":       "_xlfn.MAXIFS",
	"MINIFS":       "_xlfn.MINIFS",
	"TEXTJOIN":     "_xlfn.TEXTJOIN",
	"CONCAT":       "_xlfn.CONCAT",
	"IFNA":         "_xlfn.IFNA",
	"FORMULATEXT":  "_xlfn.FORMULATEXT",
	"ISFORMULA":    "_xlfn.ISFORMULA",
	"SHEET":        "_xlfn.SHEET",
	"SHEETS":       "_xlfn.SHEETS",
	"LET":          "_xlfn.LET",
	"LAMBDA":       "_xlfn.LAMBDA",
	"MAP":          "_xlfn.MAP",
	"REDUCE":       "_xlfn.REDUCE",
	"SCAN":         "_xlfn.SCAN",
	"SEQUENCE":     "_xlfn.SEQUENCE",
	"RANDARRAY":    "_xlfn.RANDARRAY",
	"SINGLE":       "_xlfn.SINGLE",
	"TEXTSPLIT":    "_xlfn.TEXTSPLIT",
	"TEXTBEFORE":   "_xlfn.TEXTBEFORE",
	"TEXTAFTER":    "_xlfn.TEXTAFTER",
	"VSTACK":       "_xlfn.VSTACK",
	"HSTACK":       "_xlfn.HSTACK",
	"TOCOL":        "_xlfn.TOCOL",
	"TOROW":        "_xlfn.TOROW",
	"TAKE":         "_xlfn.TAKE",
	"DROP":         "_xlfn.DROP",
	"CHOOSECOLS":   "_xlfn.CHOOSECOLS",
	"CHOOSEROWS":   "_xlfn.CHOOSEROWS",
	"REGEXTEST":    "_xlfn.REGEXTEST",
	"REGEXEXTRACT": "_xlfn.REGEXEXTRACT",
	"REGEXREPLACE": "_xlfn.REGEXREPLACE",
	"FILTER":       "_xlfn._xlws.FILTER",
	"SORT":         "_xlfn._xlws.SORT",
	"SORTBY":       "_xlfn._xlws.SORTBY",
	"UNIQUE":       "_xlfn.UNIQUE",
	"XOR":          "_xlfn.XOR",
	"DAYS":         "_xlfn.DAYS",
	"ISOWEEKNUM":   "_xlfn.ISOWEEKNUM",
	"NUMBERVALUE":  "_xlfn.NUMBERVALUE",
	"UNICHAR":      "_xlfn.UNICHAR",
	"UNICODE":      "_xlfn.UNICODE",
}

// StripXLFNPrefix strips Excel OOXML compatibility prefixes (_xlfn._xlws., _xlfn., _xlws.).
func StripXLFNPrefix(name string) string {
	upper := strings.ToUpper(strings.TrimSpace(name))
	upper = strings.TrimPrefix(upper, "_XLFN._XLWS.")
	upper = strings.TrimPrefix(upper, "_XLFN.")
	upper = strings.TrimPrefix(upper, "_XLWS.")
	return upper
}

// ResolveAlias converts a Russian, _xlfn.-prefixed, or lowercase Excel function name
// to its canonical uppercase English name.
func ResolveAlias(name string) string {
	clean := StripXLFNPrefix(name)
	if en, ok := ruToEnAliases[clean]; ok {
		return en
	}
	return clean
}

// ToXLSXFuncName converts any function name (including Russian aliases) into the exact
// canonical English OOXML name expected by Microsoft Excel (adding _xlfn. where required).
func ToXLSXFuncName(name string) string {
	en := ResolveAlias(name)
	if prefixed, ok := xlfnFuncs[en]; ok {
		return prefixed
	}
	return en
}
