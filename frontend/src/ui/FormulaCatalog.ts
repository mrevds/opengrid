/**
 * Single source of truth for the Formulas tab Function Library categories and Russian descriptions.
 * Every function listed here MUST have a signature in FormulaSignatures.ts (enforced by vitest).
 */

export interface FormulaCatalogItem {
  /** Canonical function name in the engine (or Russian name for RU-only business functions). */
  name: string;
  /** Verified Russian Excel alias, if different from name. */
  ruName?: string;
  /** Concise Russian description for category menus and the Function Wizard search. */
  desc: string;
}

export interface FormulaCategory {
  id: string;
  label: string;
  items: readonly FormulaCatalogItem[];
}

export const FORMULA_CATEGORIES: readonly FormulaCategory[] = [
  {
    id: "financial",
    label: "Финансовые",
    items: [
      { name: "PMT", ruName: "ПЛТ", desc: "Периодический платёж по кредиту или займу" },
      { name: "FV", ruName: "БС", desc: "Будущая стоимость инвестиции" },
      { name: "PV", ruName: "ПС", desc: "Приведённая (текущая) стоимость" },
      { name: "NPV", ruName: "ЧПС", desc: "Чистая приведённая стоимость потока платежей" },
      { name: "XNPV", ruName: "ЧИСТНЗ", desc: "ЧПС для нерегулярных дат платежей" },
      { name: "IRR", ruName: "ВСД", desc: "Внутренняя норма доходности" },
      { name: "XIRR", ruName: "ЧИСТВНДОХ", desc: "ВСД для нерегулярных дат" },
      { name: "RATE", ruName: "СТАВКА", desc: "Процентная ставка за период" },
      { name: "NPER", ruName: "КПЕР", desc: "Количество периодов выплат" },
      { name: "IPMT", ruName: "ПРПЛТ", desc: "Проценты за указанный период" },
      { name: "PPMT", ruName: "ОСПЛТ", desc: "Выплата основного долга за период" },
      { name: "ISPMT", desc: "Проценты при равномерном погашении долга" },
      { name: "PDURATION", ruName: "ПДЛИТ", desc: "Число периодов до достижения целевой суммы" },
      { name: "RRI", ruName: "ЭКВ.СТАВКА", desc: "Эквивалентная ставка роста инвестиции" },
      { name: "SLN", ruName: "АПЛ", desc: "Линейная амортизация за период" },
      { name: "DB", ruName: "ФУО", desc: "Амортизация методом фиксированного уменьшения остатка" },
      { name: "VDB", ruName: "ПУО", desc: "Амортизация за период с переходом на линейную" },
      { name: "AMORLINC", ruName: "АМОРУВ", desc: "Линейная амортизация с неполным первым периодом" },
      { name: "AMORDEGRC", ruName: "АМОРУМ", desc: "Ускоренная амортизация с коэффициентом срока" },
      { name: "PRICE", ruName: "ЦЕНА", desc: "Цена облигации на 100 номинала" },
      { name: "YIELD", ruName: "ДОХОД", desc: "Доходность облигации к погашению" },
      { name: "DURATION", ruName: "ДЛИТ", desc: "Дюрация Маколея облигации" },
      { name: "MDURATION", ruName: "МДЛИТ", desc: "Модифицированная дюрация облигации" },
      { name: "ACCRINT", ruName: "НАКОПДОХОД", desc: "Накопленный купонный доход (НКД)" },
      { name: "ACCRINTM", ruName: "НАКОПДОХОДПОГАШ", desc: "Накопленный доход с выплатой при погашении" },
      { name: "COUPNUM", ruName: "ЧИСЛКУПОН", desc: "Количество купонов до погашения" },
      { name: "COUPDAYBS", ruName: "ДНЕЙКУПОНДО", desc: "Дней от начала купона до расчёта" },
      { name: "COUPDAYS", ruName: "ДНЕЙКУПОН", desc: "Число дней в текущем купонном периоде" },
      { name: "PRICEDISC", ruName: "ЦЕНАСКИДКА", desc: "Цена дисконтной ценной бумаги" },
      { name: "YIELDDISC", ruName: "ДОХОДСКИДКА", desc: "Годовая доходность дисконтной бумаги" },
      { name: "RECEIVED", ruName: "ПОЛУЧЕНО", desc: "Сумма к получению при погашении" },
      { name: "TBILLPRICE", ruName: "ЦЕНАКЧЕК", desc: "Цена казначейского векселя" },
      { name: "TBILLYIELD", ruName: "ДОХОДКЧЕК", desc: "Доходность казначейского векселя" },
      { name: "DOLLARDE", ruName: "РУБЛЬ.ДЕС", desc: "Перевод дробной котировки в десятичную" },
      { name: "DOLLARFR", ruName: "РУБЛЬ.ДРОБЬ", desc: "Перевод десятичной цены в дробную" }
    ]
  },
  {
    id: "logical",
    label: "Логические",
    items: [
      { name: "IF", ruName: "ЕСЛИ", desc: "Проверка условия и выбор результата" },
      { name: "IFS", ruName: "ЕСЛИМН", desc: "Несколько условий подряд без вложенных ЕСЛИ" },
      { name: "IFERROR", ruName: "ЕСЛИОШИБКА", desc: "Запасное значение, если формула вернула ошибку" },
      { name: "IFNA", ruName: "ЕСНД", desc: "Запасное значение при ошибке #Н/Д" },
      { name: "SWITCH", ruName: "ПЕРЕКЛЮЧ", desc: "Выбор значения по списку совпадений" },
      { name: "AND", ruName: "И", desc: "ИСТИНА, если верны все условия" },
      { name: "OR", ruName: "ИЛИ", desc: "ИСТИНА, если верно хотя бы одно условие" },
      { name: "NOT", ruName: "НЕ", desc: "Инверсия логического значения" },
      { name: "XOR", ruName: "ИСКЛИЛИ", desc: "Исключающее ИЛИ" },
      { name: "LET", ruName: "ПУСТЬ", desc: "Локальные переменные внутри формулы" },
      { name: "LAMBDA", ruName: "ЛЯМБДА", desc: "Пользовательская функция прямо в ячейке" },
      { name: "ISOMITTED", desc: "Проверка, пропущен ли аргумент LAMBDA" }
    ]
  },
  {
    id: "text",
    label: "Текстовые",
    items: [
      { name: "TEXTJOIN", ruName: "ОБЪЕДИНИТЬ", desc: "Склеить диапазон текста с разделителем" },
      { name: "TEXTSPLIT", ruName: "РАЗДЕЛИТЬТЕКСТ", desc: "Разбить текст на столбцы и строки" },
      { name: "CONCAT", ruName: "СЦЕП", desc: "Объединить несколько строк или диапазонов" },
      { name: "LEFT", ruName: "ЛЕВСИМВ", desc: "Первые N символов слева" },
      { name: "RIGHT", ruName: "ПРАВСИМВ", desc: "Последние N символов справа" },
      { name: "MID", ruName: "ПСТР", desc: "Подстрока с заданной позиции" },
      { name: "LEN", ruName: "ДЛСТР", desc: "Длина строки в символах" },
      { name: "TRIM", ruName: "СЖПРОБЕЛЫ", desc: "Удалить лишние пробелы" },
      { name: "LOWER", ruName: "СТРОЧН", desc: "Перевести текст в нижний регистр" },
      { name: "UPPER", ruName: "ПРОПИСН", desc: "Перевести текст в верхний регистр" },
      { name: "SUBSTITUTE", ruName: "ПОДСТАВИТЬ", desc: "Заменить подстроку в тексте" },
      { name: "FIND", ruName: "НАЙТИ", desc: "Позиция подстроки с учётом регистра" },
      { name: "SEARCH", ruName: "ПОИСК", desc: "Поиск подстроки без учёта регистра (с * и ?)" },
      { name: "TEXT", ruName: "ТЕКСТ", desc: "Отформатировать число или дату в строку" },
      { name: "VALUE", ruName: "ЗНАЧЕН", desc: "Преобразовать текст в число" },
      { name: "REGEXTEST", desc: "Проверка строки по регулярному выражению" },
      { name: "REGEXEXTRACT", desc: "Извлечение по регулярному выражению" },
      { name: "REGEXREPLACE", desc: "Замена по регулярному выражению" }
    ]
  },
  {
    id: "datetime",
    label: "Дата и время",
    items: [
      { name: "DATE", ruName: "ДАТА", desc: "Собрать дату из года, месяца и дня" },
      { name: "TODAY", ruName: "СЕГОДНЯ", desc: "Текущая дата" },
      { name: "NOW", ruName: "ТДАТА", desc: "Текущая дата и время" },
      { name: "YEAR", ruName: "ГОД", desc: "Год из даты" },
      { name: "MONTH", ruName: "МЕСЯЦ", desc: "Номер месяца (1–12)" },
      { name: "DAY", ruName: "ДЕНЬ", desc: "День месяца (1–31)" },
      { name: "EOMONTH", ruName: "КОНМЕСЯЦА", desc: "Последний день месяца со сдвигом" },
      { name: "DATEDIF", ruName: "РАЗНДАТ", desc: "Разница между датами в годах, месяцах или днях" },
      { name: "NETWORKDAYS", ruName: "ЧИСТРАБДНИ", desc: "Количество рабочих дней между датами" },
      { name: "WORKDAY", ruName: "РАБДЕНЬ", desc: "Дата через N рабочих дней" },
      { name: "YEARFRAC", ruName: "ДОЛЯГОДА", desc: "Доля года между двумя датами" }
    ]
  },
  {
    id: "lookup",
    label: "Ссылки и массивы",
    items: [
      { name: "XLOOKUP", ruName: "ПРОСМОТРХ", desc: "Современный поиск значения в диапазоне" },
      { name: "VLOOKUP", ruName: "ВПР", desc: "Вертикальный поиск по первому столбцу таблицы" },
      { name: "HLOOKUP", ruName: "ГПР", desc: "Горизонтальный поиск по первой строке" },
      { name: "INDEX", ruName: "ИНДЕКС", desc: "Значение по номеру строки и столбца" },
      { name: "MATCH", ruName: "ПОИСКПОЗ", desc: "Позиция элемента в диапазоне" },
      { name: "XMATCH", ruName: "ПОИСКПОЗХ", desc: "Расширенный поиск позиции" },
      { name: "FILTER", ruName: "ФИЛЬТР", desc: "Отфильтровать массив по условию" },
      { name: "SORT", ruName: "СОРТ", desc: "Отсортировать диапазон динамически" },
      { name: "SORTBY", ruName: "СОРТПО", desc: "Сортировка по другому столбцу" },
      { name: "UNIQUE", ruName: "УНИК", desc: "Уникальные строки или значения" },
      { name: "GROUPBY", ruName: "ГРУПППО", desc: "Группировка и агрегация таблицы формулой" },
      { name: "PIVOTBY", ruName: "СВОДПО", desc: "Сводная таблица одной формулой" },
      { name: "TRIMRANGE", ruName: "УРЕЗДИАПАЗОН", desc: "Обрезать пустые края диапазона" },
      { name: "SEQUENCE", ruName: "ПОСЛЕД", desc: "Сгенерировать числовую последовательность" },
      { name: "VSTACK", ruName: "ВСТОЛБИК", desc: "Сложить массивы вертикально" },
      { name: "HSTACK", ruName: "ГСТОЛБИК", desc: "Сложить массивы горизонтально" },
      { name: "TAKE", ruName: "ВЗЯТЬ", desc: "Взять первые/последние строки или столбцы" },
      { name: "DROP", ruName: "СБРОСИТЬ", desc: "Отбросить крайние строки или столбцы" },
      { name: "TRANSPOSE", ruName: "ТРАНСП", desc: "Поменять строки и столбцы местами" },
      { name: "OFFSET", ruName: "СМЕЩ", desc: "Ссылка со смещением от ячейки" },
      { name: "INDIRECT", ruName: "ДВССЫЛ", desc: "Ссылка по текстовому адресу" },
      { name: "CHOOSE", ruName: "ВЫБОР", desc: "Выбор значения по номеру" },
      { name: "GETPIVOTDATA", ruName: "ПОЛУЧИТЬ.ДАННЫЕ.СВОДНОЙ.ТАБЛИЦЫ", desc: "Извлечь итог из сводной таблицы" },
      { name: "AREAS", ruName: "ОБЛАСТИ", desc: "Количество областей в ссылке" },
      { name: "BYROW", desc: "Применить LAMBDA к каждой строке массива" },
      { name: "BYCOL", desc: "Применить LAMBDA к каждому столбцу массива" },
      { name: "MAKEARRAY", desc: "Создать массив заданного размера через LAMBDA" },
      { name: "MAP", desc: "Применить LAMBDA к каждому элементу" },
      { name: "REDUCE", desc: "Свернуть массив в одно значение" },
      { name: "SCAN", desc: "Накопительная свёртка массива" }
    ]
  },
  {
    id: "math",
    label: "Математические",
    items: [
      { name: "SUM", ruName: "СУММ", desc: "Сумма чисел и диапазонов" },
      { name: "SUMIF", ruName: "СУММЕСЛИ", desc: "Сумма по одному условию" },
      { name: "SUMIFS", ruName: "СУММЕСЛИМН", desc: "Сумма по нескольким условиям" },
      { name: "SUMPRODUCT", ruName: "СУММПРОИЗВ", desc: "Сумма произведений элементов массивов" },
      { name: "SUBTOTAL", ruName: "ПРОМЕЖУТОЧНЫЕ.ИТОГИ", desc: "Итоги с учётом фильтра и вложенных итогов" },
      { name: "ROUND", ruName: "ОКРУГЛ", desc: "Округление до N знаков" },
      { name: "ROUNDUP", ruName: "ОКРУГЛВВЕРХ", desc: "Округление вверх по модулю" },
      { name: "ROUNDDOWN", ruName: "ОКРУГЛВНИЗ", desc: "Округление вниз по модулю" },
      { name: "ABS", desc: "Модуль (абсолютное значение) числа" },
      { name: "SQRT", ruName: "КОРЕНЬ", desc: "Квадратный корень" },
      { name: "POWER", ruName: "СТЕПЕНЬ", desc: "Возведение в степень" },
      { name: "MOD", ruName: "ОСТАТ", desc: "Остаток от деления" },
      { name: "INT", ruName: "ЦЕЛОЕ", desc: "Округление вниз до ближайшего целого" },
      { name: "SERIESSUM", ruName: "РЯД.СУММ", desc: "Сумма степенного ряда" },
      { name: "ACOT", desc: "Арккотангенс числа" },
      { name: "ERF", ruName: "ФОШ", desc: "Функция ошибок (интеграл вероятностей)" }
    ]
  },
  {
    id: "stats",
    label: "Статистические",
    items: [
      { name: "AVERAGE", ruName: "СРЗНАЧ", desc: "Среднее арифметическое" },
      { name: "AVERAGEIF", ruName: "СРЗНАЧЕСЛИ", desc: "Среднее по одному условию" },
      { name: "AVERAGEIFS", ruName: "СРЗНАЧЕСЛИМН", desc: "Среднее по нескольким условиям" },
      { name: "AVERAGEA", ruName: "СРЗНАЧА", desc: "Среднее с учётом текста и логических значений" },
      { name: "COUNT", ruName: "СЧЁТ", desc: "Количество числовых ячеек" },
      { name: "COUNTA", ruName: "СЧЁТЗ", desc: "Количество непустых ячеек" },
      { name: "COUNTIF", ruName: "СЧЁТЕСЛИ", desc: "Количество ячеек по условию" },
      { name: "COUNTIFS", ruName: "СЧЁТЕСЛИМН", desc: "Количество по нескольким условиям" },
      { name: "MIN", ruName: "МИН", desc: "Минимальное значение" },
      { name: "MAX", ruName: "МАКС", desc: "Максимальное значение" },
      { name: "MEDIAN", ruName: "МЕДИАНА", desc: "Медиана выборки" },
      { name: "STDEV", ruName: "СТАНДОТКЛОН", desc: "Стандартное отклонение выборки" },
      { name: "CORREL", ruName: "КОРРЕЛ", desc: "Коэффициент корреляции Пирсона" },
      { name: "PERCENTILE", ruName: "ПЕРСЕНТИЛЬ", desc: "k-й персентиль массива" },
      { name: "PERCENTRANK.INC", ruName: "ПРОЦЕНТРАНГ.ВКЛ", desc: "Процентный ранг значения в выборке" },
      { name: "RANK", ruName: "РАНГ", desc: "Ранг числа в списке" },
      { name: "LINEST", ruName: "ЛИНЕЙН", desc: "Линейная регрессия (МНК, стандартные ошибки)" },
      { name: "FORECAST", ruName: "ПРЕДСКАЗ", desc: "Линейный прогноз" },
      { name: "FORECAST.ETS", ruName: "ПРЕДСКАЗ.ETS", desc: "Сезонный прогноз (тройное сглаживание AAA)" },
      { name: "STEYX", ruName: "СТОШYX", desc: "Стандартная ошибка предсказания y по x" },
      { name: "Z.TEST", ruName: "Z.ТЕСТ", desc: "Одностороннее p-значение Z-теста" },
      { name: "F.DIST", ruName: "F.РАСП", desc: "F-распределение вероятностей" },
      { name: "CHISQ.DIST", ruName: "ХИ2.РАСП", desc: "Распределение хи-квадрат" },
      { name: "POISSON.DIST", ruName: "ПУАССОН.РАСП", desc: "Распределение Пуассона" },
      { name: "GAMMA.DIST", ruName: "ГАММА.РАСП", desc: "Гамма-распределение" },
      { name: "BETA.DIST", ruName: "БЕТА.РАСП", desc: "Бета-распределение" },
      { name: "WEIBULL.DIST", ruName: "ВЕЙБУЛЛ.РАСП", desc: "Распределение Вейбулла" },
      { name: "LOGNORM.DIST", ruName: "ЛОГНОРМ.РАСП", desc: "Логнормальное распределение" }
    ]
  },
  {
    id: "other_ru",
    label: "Для России и прочие",
    items: [
      { name: "СУММАПРОПИСЬЮ", desc: "Сумма прописью (RUB, USD, EUR, KZT, UZS) с падежами" },
      { name: "ЧИСЛОПРОПИСЬЮ", desc: "Целое число прописью по-русски" },
      { name: "НДС", desc: "Начислить или выделить НДС (20%, 10%, 5%, 7%, 22%)" },
      { name: "ВЫДЕЛИТЬНДС", desc: "Выделить сумму НДС из суммы с НДС" },
      { name: "БЕЗНДС", desc: "Очистить сумму от включённого НДС" },
      { name: "РАСПРЕДЕЛИТЬ", desc: "Распределить сумму по весам без «потерянной копейки»" },
      { name: "ИНН.ПРОВЕРКА", desc: "Проверка контрольной суммы ИНН (10 и 12 цифр)" },
      { name: "КПП.ПРОВЕРКА", desc: "Проверка формата КПП (9 символов)" },
      { name: "ОГРН.ПРОВЕРКА", desc: "Проверка контрольной цифры ОГРН / ОГРНИП" },
      { name: "СНИЛС.ПРОВЕРКА", desc: "Проверка контрольного числа СНИЛС" },
      { name: "БИК.ПРОВЕРКА", desc: "Проверка формата БИК банка РФ" },
      { name: "СЧЁТ.ПРОВЕРКА", desc: "Проверка контрольного ключа банковского счёта по БИК" },
      { name: "CELL", ruName: "ЯЧЕЙКА", desc: "Сведения об адресе, формате и типе ячейки" },
      { name: "INFO", ruName: "ИНФОРМ", desc: "Информация о среде и книге" },
      { name: "ISREF", ruName: "ЕССЫЛКА", desc: "Проверка, является ли аргумент ссылкой" },
      { name: "FORMULATEXT", ruName: "Ф.ТЕКСТ", desc: "Текст формулы из указанной ячейки" },
      { name: "ISBLANK", ruName: "ЕПУСТО", desc: "Проверка, пуста ли ячейка" },
      { name: "ISERROR", ruName: "ЕОШИБКА", desc: "Проверка на любую ошибку" },
      { name: "ISNUMBER", ruName: "ЕЧИСЛО", desc: "Проверка, является ли значение числом" }
    ]
  }
];

const DESC_MAP = new Map<string, string>();
for (const cat of FORMULA_CATEGORIES) {
  for (const item of cat.items) {
    DESC_MAP.set(item.name.toUpperCase(), item.desc);
    if (item.ruName) DESC_MAP.set(item.ruName.toUpperCase(), item.desc);
  }
}

export function getFormulaDescription(name: string): string {
  return DESC_MAP.get(name.toUpperCase()) ?? "";
}
