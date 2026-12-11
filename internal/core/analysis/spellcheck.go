package analysis

import (
	"bufio"
	"cmp"
	"os"
	"slices"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"
)

// SpellChecker validates Russian and English words offline using a built-in business/everyday
// dictionary, optional system Hunspell/wordlists, and a user-extensible personal dictionary.
type SpellChecker struct {
	mu       sync.RWMutex
	ruExact  map[string]struct{}
	ruStems  map[string]struct{}
	ruByLen  map[int][]string
	enExact  map[string]struct{}
	enByLen  map[int][]string
	userDict map[string]struct{}
}

var (
	defaultSpellOnce sync.Once
	defaultSpellInst *SpellChecker
)

// DefaultSpellChecker returns a shared, lazily initialized RU+EN spellchecker.
func DefaultSpellChecker() *SpellChecker {
	defaultSpellOnce.Do(func() {
		defaultSpellInst = NewSpellChecker()
	})
	return defaultSpellInst
}

// NewSpellChecker creates a SpellChecker loaded with built-in RU/EN vocabularies and
// any available OS Hunspell/system wordlists.
func NewSpellChecker() *SpellChecker {
	sc := &SpellChecker{
		ruExact:  make(map[string]struct{}, 1200),
		ruStems:  make(map[string]struct{}, 900),
		enExact:  make(map[string]struct{}, 2000),
		userDict: make(map[string]struct{}),
	}
	sc.loadBuiltin()
	sc.loadSystemDictionaries()
	sc.rebuildSuggestionLists()
	return sc
}

// AddUserWords registers custom user words (case-insensitive, ё normalized to е).
func (sc *SpellChecker) AddUserWords(words []string) {
	sc.mu.Lock()
	defer sc.mu.Unlock()
	for _, w := range words {
		nw := normalizeSpellWord(w)
		if nw != "" {
			sc.userDict[nw] = struct{}{}
		}
	}
}

// CheckText extracts words from text and returns every unrecognized word (in order of appearance)
// with up to 6 ranked replacement suggestions.
func (sc *SpellChecker) CheckText(text string, extraUserWords map[string]struct{}) []SpellFinding {
	sc.mu.RLock()
	defer sc.mu.RUnlock()

	tokens := extractSpellTokens(text)
	if len(tokens) == 0 {
		return nil
	}
	var out []SpellFinding
	for _, tok := range tokens {
		if sc.isKnownLocked(tok, extraUserWords) {
			continue
		}
		out = append(out, SpellFinding{
			Word:        tok,
			Suggestions: sc.suggestLocked(tok, 6),
		})
	}
	return out
}

// SpellFinding is a single unrecognized word and its ranked replacement suggestions.
type SpellFinding struct {
	Word        string
	Suggestions []string
}

func (sc *SpellChecker) isKnownLocked(raw string, extra map[string]struct{}) bool {
	if shouldIgnoreToken(raw) {
		return true
	}
	w := normalizeSpellWord(raw)
	if utf8.RuneCountInString(w) <= 1 {
		return true
	}
	if _, ok := sc.userDict[w]; ok {
		return true
	}
	if _, ok := extra[w]; ok {
		return true
	}
	if isCyrillicWord(w) {
		if _, ok := sc.ruExact[w]; ok {
			return true
		}
		return sc.matchesRussianStemLocked(w)
	}
	if isLatinWord(w) {
		if _, ok := sc.enExact[w]; ok {
			return true
		}
		return sc.matchesEnglishInflectionLocked(w)
	}
	// Mixed script or non-RU/EN tokens (e.g. identifiers) are ignored.
	return true
}

func (sc *SpellChecker) matchesRussianStemLocked(w string) bool {
	runes := []rune(w)
	if len(runes) < 3 {
		return false
	}
	// Check exact stem + common Russian inflectional endings (1..4 runes).
	for _, suf := range ruInflectionSuffixes {
		sr := []rune(suf)
		if len(runes) > len(sr)+1 && strings.HasSuffix(w, suf) {
			stem := string(runes[:len(runes)-len(sr)])
			if _, ok := sc.ruStems[stem]; ok {
				return true
			}
			if _, ok := sc.ruExact[stem]; ok {
				return true
			}
		}
	}
	_, ok := sc.ruStems[w]
	return ok
}

func (sc *SpellChecker) matchesEnglishInflectionLocked(w string) bool {
	if len(w) < 4 {
		return false
	}
	try := func(cand string) bool {
		_, ok := sc.enExact[cand]
		return ok
	}
	if strings.HasSuffix(w, "ies") && len(w) > 4 && try(w[:len(w)-3]+"y") {
		return true
	}
	if strings.HasSuffix(w, "ied") && len(w) > 4 && try(w[:len(w)-3]+"y") {
		return true
	}
	for _, suf := range []string{"s", "es", "ed", "d", "ing", "er", "est", "ly", "tion", "ment"} {
		if len(w) > len(suf)+2 && strings.HasSuffix(w, suf) {
			base := w[:len(w)-len(suf)]
			if try(base) || try(base+"e") {
				return true
			}
			// Doubled final consonant: "running" -> "run", "stopped" -> "stop".
			if len(base) >= 3 && base[len(base)-1] == base[len(base)-2] && try(base[:len(base)-1]) {
				return true
			}
		}
	}
	return false
}

func (sc *SpellChecker) suggestLocked(raw string, limit int) []string {
	w := normalizeSpellWord(raw)
	runes := []rune(w)
	n := len(runes)
	if n == 0 {
		return nil
	}
	maxDist := 2
	if n <= 4 {
		maxDist = 1
	}

	var byLen map[int][]string
	switch {
	case isCyrillicWord(w):
		byLen = sc.ruByLen
	case isLatinWord(w):
		byLen = sc.enByLen
	default:
		return nil
	}

	type cand struct {
		word string
		dist int
	}
	var hits []cand
	for candLen := max(2, n-maxDist); candLen <= n+maxDist; candLen++ {
		for _, dw := range byLen[candLen] {
			d := levenshteinRunes(runes, []rune(dw))
			if d <= maxDist {
				hits = append(hits, cand{word: dw, dist: d})
			}
		}
	}
	slices.SortFunc(hits, func(a, b cand) int {
		return cmp.Or(cmp.Compare(a.dist, b.dist), cmp.Compare(a.word, b.word))
	})
	if len(hits) > limit {
		hits = hits[:limit]
	}
	capFirst := isFirstUpper(raw)
	out := make([]string, len(hits))
	for i, h := range hits {
		if capFirst {
			out[i] = capitalizeFirst(h.word)
		} else {
			out[i] = h.word
		}
	}
	return out
}

// ReplaceWordInText replaces the first whole-word occurrence of wrongWord in text with replacement.
func ReplaceWordInText(text, wrongWord, replacement string) string {
	if wrongWord == "" {
		return text
	}
	runes := []rune(text)
	target := []rune(wrongWord)
	for i := 0; i <= len(runes)-len(target); i++ {
		if string(runes[i:i+len(target)]) != wrongWord {
			continue
		}
		leftOK := i == 0 || !isWordRune(runes[i-1])
		rightOK := i+len(target) == len(runes) || !isWordRune(runes[i+len(target)])
		if leftOK && rightOK {
			var b strings.Builder
			b.WriteString(string(runes[:i]))
			b.WriteString(replacement)
			b.WriteString(string(runes[i+len(target):]))
			return b.String()
		}
	}
	return strings.Replace(text, wrongWord, replacement, 1)
}

func extractSpellTokens(text string) []string {
	var tokens []string
	// Skip URLs and email addresses by splitting on whitespace first.
	for _, chunk := range strings.Fields(text) {
		low := strings.ToLower(chunk)
		if strings.Contains(low, "://") || strings.Contains(low, "@") || strings.HasPrefix(low, "www.") {
			continue
		}
		runes := []rune(chunk)
		start := -1
		for i := 0; i <= len(runes); i++ {
			inWord := i < len(runes) && isWordRune(runes[i])
			if inWord && start < 0 {
				start = i
			} else if !inWord && start >= 0 {
				tokens = append(tokens, string(runes[start:i]))
				start = -1
			}
		}
	}
	return tokens
}

func isWordRune(r rune) bool {
	return unicode.IsLetter(r)
}

func shouldIgnoreToken(tok string) bool {
	runes := []rune(tok)
	if len(runes) <= 1 {
		return true
	}
	// Ignore ALL-CAPS acronyms (НДС, ИНН, КПП, ООО, ПАО, USD, KPI, SQL, etc.).
	allUpper := true
	for _, r := range runes {
		if unicode.IsLetter(r) && !unicode.IsUpper(r) {
			allUpper = false
			break
		}
	}
	return allUpper && len(runes) <= 6
}

func normalizeSpellWord(w string) string {
	s := strings.ToLower(strings.TrimSpace(w))
	return strings.ReplaceAll(s, "ё", "е")
}

func isCyrillicWord(w string) bool {
	for _, r := range w {
		if !unicode.In(r, unicode.Cyrillic) {
			return false
		}
	}
	return w != ""
}

func isLatinWord(w string) bool {
	for _, r := range w {
		if !unicode.In(r, unicode.Latin) {
			return false
		}
	}
	return w != ""
}

func isFirstUpper(s string) bool {
	r, _ := utf8.DecodeRuneInString(s)
	return unicode.IsUpper(r)
}

func capitalizeFirst(s string) string {
	r, size := utf8.DecodeRuneInString(s)
	if r == utf8.RuneError {
		return s
	}
	return string(unicode.ToUpper(r)) + s[size:]
}

func (sc *SpellChecker) loadSystemDictionaries() {
	// Load system Hunspell .dic or plain wordlists when present (best-effort, fast cap).
	enPaths := []string{
		"/usr/share/hunspell/en_US.dic",
		"/usr/share/myspell/dicts/en_US.dic",
		"/usr/share/dict/words",
	}
	for _, p := range enPaths {
		if sc.loadDictFile(p, false, 60_000) {
			break
		}
	}
	ruPaths := []string{
		"/usr/share/hunspell/ru_RU.dic",
		"/usr/share/myspell/dicts/ru_RU.dic",
	}
	for _, p := range ruPaths {
		if sc.loadDictFile(p, true, 120_000) {
			break
		}
	}
}

func (sc *SpellChecker) loadDictFile(path string, isRu bool, maxWords int) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer func() { _ = f.Close() }()
	scanner := bufio.NewScanner(f)
	count := 0
	for scanner.Scan() && count < maxWords {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		// Hunspell .dic format: "word/FLAGS".
		if slash := strings.IndexByte(line, '/'); slash >= 0 {
			line = line[:slash]
		}
		w := normalizeSpellWord(line)
		if utf8.RuneCountInString(w) < 2 {
			continue
		}
		if isRu && isCyrillicWord(w) {
			sc.ruExact[w] = struct{}{}
			count++
		} else if !isRu && isLatinWord(w) {
			sc.enExact[w] = struct{}{}
			count++
		}
	}
	return count > 0
}

func (sc *SpellChecker) rebuildSuggestionLists() {
	sc.ruByLen = make(map[int][]string)
	for w := range sc.ruExact {
		l := utf8.RuneCountInString(w)
		sc.ruByLen[l] = append(sc.ruByLen[l], w)
	}
	for l := range sc.ruByLen {
		slices.Sort(sc.ruByLen[l])
	}

	sc.enByLen = make(map[int][]string)
	for w := range sc.enExact {
		l := utf8.RuneCountInString(w)
		sc.enByLen[l] = append(sc.enByLen[l], w)
	}
	for l := range sc.enByLen {
		slices.Sort(sc.enByLen[l])
	}
}

var ruInflectionSuffixes = []string{
	"ами", "ями", "ами", "ого", "его", "ому", "ему", "ыми", "ими", "ение", "ание", "ость",
	"ости", "остей", "ация", "ации", "ацию", "аций", "ов", "ев", "ей", "ам", "ям", "ах", "ях",
	"ом", "ем", "ой", "ей", "ую", "юю", "ые", "ие", "ых", "их", "ым", "им", "ый", "ий", "ое", "ее",
	"ая", "яя", "ать", "ять", "ить", "еть", "ет", "ут", "ют", "ит", "ат", "ят", "ал", "ил", "ел",
	"а", "я", "у", "ю", "ы", "и", "е", "о", "ь",
}

func (sc *SpellChecker) loadBuiltin() {
	// Core Russian accounting, finance, office, spreadsheet, and everyday vocabulary.
	for _, w := range strings.Fields(builtinRussianWords) {
		nw := normalizeSpellWord(w)
		if nw == "" {
			continue
		}
		sc.ruExact[nw] = struct{}{}
		runes := []rune(nw)
		if len(runes) >= 4 {
			sc.ruStems[nw] = struct{}{}
			// Add stem trimmed by 1 or 2 trailing vowel/ending runes for Russian declensions.
			last := runes[len(runes)-1]
			if strings.ContainsRune("аяуеыиоьй", last) {
				sc.ruStems[string(runes[:len(runes)-1])] = struct{}{}
			}
			if len(runes) >= 6 {
				tail2 := string(runes[len(runes)-2:])
				switch tail2 {
				case "ие", "ия", "ый", "ий", "ой", "ая", "ое", "ть", "ов", "ев":
					sc.ruStems[string(runes[:len(runes)-2])] = struct{}{}
				}
			}
		}
	}
	// Core English business, accounting, spreadsheet, and everyday vocabulary.
	for _, w := range strings.Fields(builtinEnglishWords) {
		nw := normalizeSpellWord(w)
		if nw != "" {
			sc.enExact[nw] = struct{}{}
		}
	}
}

const builtinRussianWords = `
привет добрый день утро вечер спасибо пожалуйста здравствуйте
книга лист таблица ячейка строка столбец диапазон формула функция значение сумма итог итого всего
бухгалтерия бухгалтер учёт налог налоги выручка доход расход прибыль убыток баланс актив пассив сальдо оборот
договор контракт сделка акт накладная счёт фактура платёж оплата выписка банк банковский касса кредит дебет
аванс зарплата оклад премия отпуск отпускные больничный табель амортизация инвентаризация сверка
контрагент клиент поставщик покупатель партнёр компания организация предприятие фирма отдел филиал
товар услуга продукт заказ поставка отгрузка склад остаток количество цена стоимость скидка ставка процент
валюта рубль рублей копейка доллар евро тенге бюджет план факт прогноз сценарий анализ отчёт статистика
дата период месяц квартал год неделя рабочий выходной январь февраль март апрель май июнь июль август сентябрь октябрь ноябрь декабрь
понедельник вторник среда четверг пятница суббота воскресенье
город адрес телефон почта имя фамилия отчество сотрудник руководитель директор менеджер аналитик
москва казань пермь самара новосибирск екатеринбург петербург россия север юг запад восток регион
альфа бета гамма дельта вектор ромашка сигма омега
данные фильтр сортировка поиск замена проверка ошибка предупреждение примечание комментарий ссылка график диаграмма сводная
печать страница поля заголовок колонтитул масштаб вид сетка защита пароль структура файл сохранить открыть создать удалить добавить изменить
среднее минимум максимум отклонение дисперсия корреляция регрессия медиана мода доля рост снижение динамика
новый старый первый второй третий последний общий частный прямой обратный верхний нижний левый правый главный основной дополнительный
большой малый высокий низкий полный пустой активный текущий прошлый будущий следующий предыдущий
включая кроме через после перед между внутри около свыше итоговый предварительный финальный утверждено согласовано проверено черновик
работа проект задача срок статус выполнено готово ожидание отмена подтверждение описание название номер код индекс серия
`

const builtinEnglishWords = `
hello world good morning evening thanks please welcome
workbook sheet table cell row column range formula function value total sum average count min max
accounting accountant tax revenue income expense profit loss balance asset liability credit debit invoice payment receipt statement bank
contract agreement order delivery shipment product service item price cost discount rate percent margin budget forecast scenario analysis report statistics
date period day week month quarter year january february march april may june july august september october november december
monday tuesday wednesday thursday friday saturday sunday
company client customer vendor supplier partner department branch office manager director analyst employee
city address phone email name title description code number status active pending done cancel draft approved verified
data filter sort search replace check error warning note comment link chart graph pivot print page header footer margin zoom view grid protect password file save open create delete add edit
new old first second third last main primary extra high low full empty current previous next
work project task deadline metric target actual variance growth trend model solver linear nonlinear
receive believe achieve separate calendar necessary business financial quarterly annual monthly weekly daily
`
