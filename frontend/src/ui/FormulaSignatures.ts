const SIGNATURES: Record<string, string> = {
  SUM: "SUM(number1, [number2], ...)",
  AVERAGE: "AVERAGE(number1, [number2], ...)",
  SUMIF: "SUMIF(range, criteria, [sum_range])",
  SUMIFS: "SUMIFS(sum_range, criteria_range1, criteria1, ...)",
  COUNTIF: "COUNTIF(range, criteria)",
  COUNTIFS: "COUNTIFS(criteria_range1, criteria1, ...)",
  AVERAGEIF: "AVERAGEIF(range, criteria, [average_range])",
  AVERAGEIFS: "AVERAGEIFS(avg_range, criteria_range1, criteria1, ...)",
  SUMPRODUCT: "SUMPRODUCT(array1, [array2], ...)",
  IF: "IF(logical_test, value_if_true, [value_if_false])",
  IFS: "IFS(test1, value1, [test2, value2], ...)",
  IFERROR: "IFERROR(value, value_if_error)",
  IFNA: "IFNA(value, value_if_na)",
  SWITCH: "SWITCH(expression, value1, result1, ..., [default])",
  AND: "AND(logical1, [logical2], ...)",
  OR: "OR(logical1, [logical2], ...)",
  NOT: "NOT(logical)",
  XOR: "XOR(logical1, [logical2], ...)",
  // Core Math, Text, Date, Lookup, Finance & Stats signatures for Function Library
  ROUND: "ROUND(number, num_digits)",
  ROUNDUP: "ROUNDUP(number, num_digits)",
  ROUNDDOWN: "ROUNDDOWN(number, num_digits)",
  ABS: "ABS(number)",
  SQRT: "SQRT(number)",
  MOD: "MOD(number, divisor)",
  INT: "INT(number)",
  POWER: "POWER(number, power)",
  LEFT: "LEFT(text, [num_chars])",
  RIGHT: "RIGHT(text, [num_chars])",
  MID: "MID(text, start_num, num_chars)",
  LEN: "LEN(text)",
  TRIM: "TRIM(text)",
  LOWER: "LOWER(text)",
  UPPER: "UPPER(text)",
  CONCAT: "CONCAT(text1, [text2], ...)",
  FIND: "FIND(find_text, within_text, [start_num])",
  SEARCH: "SEARCH(find_text, within_text, [start_num])",
  TEXT: "TEXT(value, format_text)",
  VALUE: "VALUE(text)",
  DATE: "DATE(year, month, day)",
  TODAY: "TODAY()",
  NOW: "NOW()",
  YEAR: "YEAR(serial_number)",
  MONTH: "MONTH(serial_number)",
  DAY: "DAY(serial_number)",
  WORKDAY: "WORKDAY(start_date, days, [holidays])",
  YEARFRAC: "YEARFRAC(start_date, end_date, [basis])",
  CHOOSE: "CHOOSE(index_num, value1, [value2], ...)",
  TRANSPOSE: "TRANSPOSE(array)",
  SORTBY: "SORTBY(array, by_array1, [sort_order1], ...)",
  COUNT: "COUNT(value1, [value2], ...)",
  COUNTA: "COUNTA(value1, [value2], ...)",
  MIN: "MIN(number1, [number2], ...)",
  MAX: "MAX(number1, [number2], ...)",
  MEDIAN: "MEDIAN(number1, [number2], ...)",
  LINEST: "LINEST(known_y's, [known_x's], [const], [stats])",
  RATE: "RATE(nper, pmt, pv, [fv], [type], [guess])",
  NPER: "NPER(rate, pmt, pv, [fv], [type])",
  IPMT: "IPMT(rate, per, nper, pv, [fv], [type])",
  PPMT: "PPMT(rate, per, nper, pv, [fv], [type])",
  SLN: "SLN(cost, salvage, life)",
  DB: "DB(cost, salvage, life, period, [month])",
  VDB: "VDB(cost, salvage, life, start_period, end_period, [factor], [no_switch])",
  FORMULATEXT: "FORMULATEXT(reference)",
  ISBLANK: "ISBLANK(value)",
  ISERROR: "ISERROR(value)",
  ISNUMBER: "ISNUMBER(value)",
  VLOOKUP: "VLOOKUP(lookup_value, table_array, col_index_num, [range_lookup])",
  HLOOKUP: "HLOOKUP(lookup_value, table_array, row_index_num, [range_lookup])",
  XLOOKUP: "XLOOKUP(lookup_value, lookup_array, return_array, [if_not_found], [match_mode], [search_mode])",
  INDEX: "INDEX(array, row_num, [column_num])",
  MATCH: "MATCH(lookup_value, lookup_array, [match_type])",
  XMATCH: "XMATCH(lookup_value, lookup_array, [match_mode], [search_mode])",
  FILTER: "FILTER(array, include, [if_empty])",
  SORT: "SORT(array, [sort_index], [sort_order])",
  UNIQUE: "UNIQUE(array)",
  SEQUENCE: "SEQUENCE(rows, [columns], [start], [step])",
  VSTACK: "VSTACK(array1, [array2], ...)",
  HSTACK: "HSTACK(array1, [array2], ...)",
  TOCOL: "TOCOL(array, [ignore])",
  TOROW: "TOROW(array, [ignore])",
  TAKE: "TAKE(array, rows, [columns])",
  DROP: "DROP(array, rows, [columns])",
  CHOOSECOLS: "CHOOSECOLS(array, col_num1, [col_num2], ...)",
  CHOOSEROWS: "CHOOSEROWS(array, row_num1, [row_num2], ...)",
  REGEXTEST: "REGEXTEST(text, pattern, [case_sensitivity])",
  REGEXEXTRACT: "REGEXEXTRACT(text, pattern)",
  REGEXREPLACE: "REGEXREPLACE(text, pattern, replacement)",
  LET: "LET(name1, value1, ..., calculation)",
  LAMBDA: "LAMBDA([param1, ...], calculation)",
  MAP: "MAP(array, lambda)",
  REDUCE: "REDUCE(initial_value, array, lambda)",
  SCAN: "SCAN(initial_value, array, lambda)",
  OFFSET: "OFFSET(reference, rows, cols, [height], [width])",
  INDIRECT: "INDIRECT(ref_text)",
  SUBTOTAL: "SUBTOTAL(function_num, ref1, ...)",
  PMT: "PMT(rate, nper, pv, [fv], [type])",
  FV: "FV(rate, nper, pmt, [pv], [type])",
  PV: "PV(rate, nper, pmt, [fv], [type])",
  NPV: "NPV(rate, value1, [value2], ...)",
  IRR: "IRR(values, [guess])",
  XIRR: "XIRR(values, dates, [guess])",
  XNPV: "XNPV(rate, values, dates)",
  ISPMT: "ISPMT(rate, per, nper, pv)",
  PDURATION: "PDURATION(rate, pv, fv)",
  RRI: "RRI(nper, pv, fv)",
  ACCRINT: "ACCRINT(issue, first_interest, settlement, rate, par, frequency, [basis], [calc_method])",
  ACCRINTM: "ACCRINTM(issue, settlement, rate, [par], [basis])",
  COUPDAYBS: "COUPDAYBS(settlement, maturity, frequency, [basis])",
  COUPDAYS: "COUPDAYS(settlement, maturity, frequency, [basis])",
  COUPDAYSNC: "COUPDAYSNC(settlement, maturity, frequency, [basis])",
  COUPNCD: "COUPNCD(settlement, maturity, frequency, [basis])",
  COUPNUM: "COUPNUM(settlement, maturity, frequency, [basis])",
  COUPPCD: "COUPPCD(settlement, maturity, frequency, [basis])",
  PRICE: "PRICE(settlement, maturity, rate, yld, redemption, frequency, [basis])",
  YIELD: "YIELD(settlement, maturity, rate, pr, redemption, frequency, [basis])",
  DURATION: "DURATION(settlement, maturity, coupon, yld, frequency, [basis])",
  MDURATION: "MDURATION(settlement, maturity, coupon, yld, frequency, [basis])",
  PRICEDISC: "PRICEDISC(settlement, maturity, discount, redemption, [basis])",
  PRICEMAT: "PRICEMAT(settlement, maturity, issue, rate, yld, [basis])",
  YIELDDISC: "YIELDDISC(settlement, maturity, pr, redemption, [basis])",
  YIELDMAT: "YIELDMAT(settlement, maturity, issue, rate, pr, [basis])",
  RECEIVED: "RECEIVED(settlement, maturity, investment, discount, [basis])",
  TBILLPRICE: "TBILLPRICE(settlement, maturity, discount)",
  TBILLYIELD: "TBILLYIELD(settlement, maturity, pr)",
  TBILLEQ: "TBILLEQ(settlement, maturity, discount)",
  DOLLARDE: "DOLLARDE(fractional_dollar, fraction)",
  DOLLARFR: "DOLLARFR(decimal_dollar, fraction)",
  AMORLINC: "AMORLINC(cost, date_purchased, first_period, salvage, period, rate, [basis])",
  AMORDEGRC: "AMORDEGRC(cost, date_purchased, first_period, salvage, period, rate, [basis])",
  TEXTJOIN: "TEXTJOIN(delimiter, ignore_empty, text1, ...)",
  TEXTSPLIT: "TEXTSPLIT(text, col_delimiter, [row_delimiter])",
  SUBSTITUTE: "SUBSTITUTE(text, old_text, new_text, [instance_num])",
  DATEDIF: "DATEDIF(start_date, end_date, unit)",
  NETWORKDAYS: "NETWORKDAYS(start_date, end_date, [holidays])",
  EOMONTH: "EOMONTH(start_date, months)",
  RANK: "RANK(number, ref, [order])",
  PERCENTILE: "PERCENTILE(array, k)",
  STDEV: "STDEV(number1, [number2], ...)",
  CORREL: "CORREL(array1, array2)",
  FORECAST: "FORECAST(x, known_ys, known_xs)",
  // Russian aliases
  "СУММ": "СУММ(число1; [число2]; ...)",
  "СУММЕСЛИ": "СУММЕСЛИ(диапазон; критерий; [диапазон_суммирования])",
  "СУММЕСЛИМН": "СУММЕСЛИМН(диапазон_суммирования; диапазон_условия1; условие1; ...)",
  "ВПР": "ВПР(искомое_значение; таблица; номер_столбца; [интервальный_просмотр])",
  "ПРОСМОТРХ": "ПРОСМОТРХ(искомое; массив_поиска; массив_возврата; [если_не_найдено])",
  "ЕСЛИ": "ЕСЛИ(лог_выражение; значение_если_истина; [значение_если_ложь])",
  "ЕСЛИОШИБКА": "ЕСЛИОШИБКА(значение; значение_если_ошибка)",
  "ИНДЕКС": "ИНДЕКС(массив; номер_строки; [номер_столбца])",
  "ПОИСКПОЗ": "ПОИСКПОЗ(искомое_значение; массив; [тип_сопоставления])",
  "ФИЛЬТР": "ФИЛЬТР(массив; включить; [если_пусто])",
  "ПДЛИТ": "ПДЛИТ(ставка; пс; бс)",
  "ЭКВ.СТАВКА": "ЭКВ.СТАВКА(кпер; пс; бс)",
  "НАКОПДОХОД": "НАКОПДОХОД(дата_выпуска; первый_выплат; дата_согл; ставка; номинал; частота; [базис]; [метод])",
  "НАКОПДОХОДПОГАШ": "НАКОПДОХОДПОГАШ(дата_выпуска; дата_согл; ставка; [номинал]; [базис])",
  "ДНЕЙКУПОНДО": "ДНЕЙКУПОНДО(дата_согл; дата_вступл_в_силу; частота; [базис])",
  "ДНЕЙКУПОН": "ДНЕЙКУПОН(дата_согл; дата_вступл_в_силу; частота; [базис])",
  "ДНЕЙКУПОНПОСЛЕ": "ДНЕЙКУПОНПОСЛЕ(дата_согл; дата_вступл_в_силу; частота; [базис])",
  "ДАТАКУПОНПОСЛЕ": "ДАТАКУПОНПОСЛЕ(дата_согл; дата_вступл_в_силу; частота; [базис])",
  "ЧИСЛКУПОН": "ЧИСЛКУПОН(дата_согл; дата_вступл_в_силу; частота; [базис])",
  "ДАТАКУПОНДО": "ДАТАКУПОНДО(дата_согл; дата_вступл_в_силу; частота; [базис])",
  "ЦЕНА": "ЦЕНА(дата_согл; дата_вступл_в_силу; ставка; доход; погашение; частота; [базис])",
  "ДОХОД": "ДОХОД(дата_согл; дата_вступл_в_силу; ставка; цена; погашение; частота; [базис])",
  "ДЛИТ": "ДЛИТ(дата_согл; дата_вступл_в_силу; купон; доход; частота; [базис])",
  "МДЛИТ": "МДЛИТ(дата_согл; дата_вступл_в_силу; купон; доход; частота; [базис])",
  "ЦЕНАСКИДКА": "ЦЕНАСКИДКА(дата_согл; дата_вступл_в_силу; скидка; погашение; [базис])",
  "ЦЕНАПОГАШ": "ЦЕНАПОГАШ(дата_согл; дата_вступл_в_силу; дата_выпуска; ставка; доход; [базис])",
  "ДОХОДСКИДКА": "ДОХОДСКИДКА(дата_согл; дата_вступл_в_силу; цена; погашение; [базис])",
  "ДОХОДПОГАШ": "ДОХОДПОГАШ(дата_согл; дата_вступл_в_силу; дата_выпуска; ставка; цена; [базис])",
  "ПОЛУЧЕНО": "ПОЛУЧЕНО(дата_согл; дата_вступл_в_силу; инвестиция; скидка; [базис])",
  "ЦЕНАКЧЕК": "ЦЕНАКЧЕК(дата_согл; дата_вступл_в_силу; скидка)",
  "ДОХОДКЧЕК": "ДОХОДКЧЕК(дата_согл; дата_вступл_в_силу; цена)",
  "РАВНОКЧЕК": "РАВНОКЧЕК(дата_согл; дата_вступл_в_силу; скидка)",
  "РУБЛЬ.ДЕС": "РУБЛЬ.ДЕС(дробное_число; дробь)",
  "РУБЛЬ.ДРОБЬ": "РУБЛЬ.ДРОБЬ(десятичное_число; дробь)",
  "АМОРУВ": "АМОРУВ(нач_стоимость; дата_приобр; первый_период; ост_стоимость; период; ставка; [базис])",
  "АМОРУМ": "АМОРУМ(нач_стоимость; дата_приобр; первый_период; ост_стоимость; период; ставка; [базис])",
  // Wave 2.2 Statistics (EN)
  AVERAGEA: "AVERAGEA(value1, [value2], ...)",
  MAXA: "MAXA(value1, [value2], ...)",
  MINA: "MINA(value1, [value2], ...)",
  PERCENTRANK: "PERCENTRANK(array, x, [significance])",
  "PERCENTRANK.INC": "PERCENTRANK.INC(array, x, [significance])",
  "PERCENTRANK.EXC": "PERCENTRANK.EXC(array, x, [significance])",
  STEYX: "STEYX(known_y's, known_x's)",
  "Z.TEST": "Z.TEST(array, x, [sigma])",
  ZTEST: "ZTEST(array, x, [sigma])",
  "F.DIST": "F.DIST(x, deg_freedom1, deg_freedom2, cumulative)",
  "F.DIST.RT": "F.DIST.RT(x, deg_freedom1, deg_freedom2)",
  FDIST: "FDIST(x, deg_freedom1, deg_freedom2)",
  "F.INV": "F.INV(probability, deg_freedom1, deg_freedom2)",
  "F.INV.RT": "F.INV.RT(probability, deg_freedom1, deg_freedom2)",
  FINV: "FINV(probability, deg_freedom1, deg_freedom2)",
  "CHISQ.DIST": "CHISQ.DIST(x, deg_freedom, cumulative)",
  "CHISQ.INV": "CHISQ.INV(probability, deg_freedom)",
  "CHISQ.INV.RT": "CHISQ.INV.RT(probability, deg_freedom)",
  CHIINV: "CHIINV(probability, deg_freedom)",
  "POISSON.DIST": "POISSON.DIST(x, mean, cumulative)",
  POISSON: "POISSON(x, mean, cumulative)",
  "EXPON.DIST": "EXPON.DIST(x, lambda, cumulative)",
  EXPONDIST: "EXPONDIST(x, lambda, cumulative)",
  GAMMA: "GAMMA(number)",
  GAMMALN: "GAMMALN(x)",
  "GAMMALN.PRECISE": "GAMMALN.PRECISE(x)",
  "GAMMA.DIST": "GAMMA.DIST(x, alpha, beta, cumulative)",
  GAMMADIST: "GAMMADIST(x, alpha, beta, cumulative)",
  "GAMMA.INV": "GAMMA.INV(probability, alpha, beta)",
  GAMMAINV: "GAMMAINV(probability, alpha, beta)",
  "BETA.DIST": "BETA.DIST(x, alpha, beta, cumulative, [A], [B])",
  BETADIST: "BETADIST(x, alpha, beta, [A], [B])",
  "BETA.INV": "BETA.INV(probability, alpha, beta, [A], [B])",
  BETAINV: "BETAINV(probability, alpha, beta, [A], [B])",
  "WEIBULL.DIST": "WEIBULL.DIST(x, alpha, beta, cumulative)",
  WEIBULL: "WEIBULL(x, alpha, beta, cumulative)",
  "LOGNORM.DIST": "LOGNORM.DIST(x, mean, standard_dev, cumulative)",
  LOGNORMDIST: "LOGNORMDIST(x, mean, standard_dev)",
  "LOGNORM.INV": "LOGNORM.INV(probability, mean, standard_dev)",
  LOGINV: "LOGINV(probability, mean, standard_dev)",
  "HYPGEOM.DIST": "HYPGEOM.DIST(sample_s, number_sample, population_s, number_pop, cumulative)",
  HYPGEOMDIST: "HYPGEOMDIST(sample_s, number_sample, population_s, number_pop)",
  "NEGBINOM.DIST": "NEGBINOM.DIST(number_f, number_s, probability_s, cumulative)",
  NEGBINOMDIST: "NEGBINOMDIST(number_f, number_s, probability_s)",
  "BINOM.INV": "BINOM.INV(trials, probability_s, alpha)",
  CRITBINOM: "CRITBINOM(trials, probability_s, alpha)",
  "FORECAST.ETS": "FORECAST.ETS(target_date, values, timeline, [seasonality], [data_completion], [aggregation])",
  "FORECAST.ETS.CONFINT": "FORECAST.ETS.CONFINT(target_date, values, timeline, [confidence_level], [seasonality], [data_completion], [aggregation])",
  "FORECAST.ETS.SEASONALITY": "FORECAST.ETS.SEASONALITY(values, timeline, [data_completion], [aggregation])",
  "FORECAST.ETS.STAT": "FORECAST.ETS.STAT(values, timeline, statistic_type, [seasonality], [data_completion], [aggregation])",
  // Wave 2.2 Statistics (RU)
  "СРЗНАЧА": "СРЗНАЧА(значение1; [значение2]; ...)",
  "МАКСА": "МАКСА(значение1; [значение2]; ...)",
  "МИНА": "МИНА(значение1; [значение2]; ...)",
  "ПРОЦЕНТРАНГ": "ПРОЦЕНТРАНГ(массив; x; [значимость])",
  "ПРОЦЕНТРАНГ.ВКЛ": "ПРОЦЕНТРАНГ.ВКЛ(массив; x; [значимость])",
  "ПРОЦЕНТРАНГ.ИСКЛ": "ПРОЦЕНТРАНГ.ИСКЛ(массив; x; [значимость])",
  "СТОШYX": "СТОШYX(известные_значения_y; известные_значения_x)",
  "Z.ТЕСТ": "Z.ТЕСТ(массив; x; [сигма])",
  "ZТЕСТ": "ZТЕСТ(массив; x; [сигма])",
  "F.РАСП": "F.РАСП(x; степени_свободы1; степени_свободы2; интегральная)",
  "F.РАСП.ПХ": "F.РАСП.ПХ(x; степени_свободы1; степени_свободы2)",
  "FРАСП": "FРАСП(x; степени_свободы1; степени_свободы2)",
  "F.ОБР": "F.ОБР(вероятность; степени_свободы1; степени_свободы2)",
  "F.ОБР.ПХ": "F.ОБР.ПХ(вероятность; степени_свободы1; степени_свободы2)",
  "FРАСПОБР": "FРАСПОБР(вероятность; степени_свободы1; степени_свободы2)",
  "ХИ2.РАСП": "ХИ2.РАСП(x; степени_свободы; интегральная)",
  "ХИ2.ОБР": "ХИ2.ОБР(вероятность; степени_свободы)",
  "ХИ2.ОБР.ПХ": "ХИ2.ОБР.ПХ(вероятность; степени_свободы)",
  "ХИ2ОБР": "ХИ2ОБР(вероятность; степени_свободы)",
  "ПУАССОН.РАСП": "ПУАССОН.РАСП(x; среднее; интегральная)",
  "ПУАССОН": "ПУАССОН(x; среднее; интегральная)",
  "ЭКСП.РАСП": "ЭКСП.РАСП(x; лямбда; интегральная)",
  "ЭКСПРАСП": "ЭКСПРАСП(x; лямбда; интегральная)",
  "ГАММА": "ГАММА(число)",
  "ГАММАНЛОГ": "ГАММАНЛОГ(x)",
  "ГАММАНЛОГ.ТОЧН": "ГАММАНЛОГ.ТОЧН(x)",
  "ГАММА.РАСП": "ГАММА.РАСП(x; альфа; бета; интегральная)",
  "ГАММАРАСП": "ГАММАРАСП(x; альфа; бета; интегральная)",
  "ГАММА.ОБР": "ГАММА.ОБР(вероятность; альфа; бета)",
  "ГАММАОБР": "ГАММАОБР(вероятность; альфа; бета)",
  "БЕТА.РАСП": "БЕТА.РАСП(x; альфа; бета; интегральная; [A]; [B])",
  "БЕТАРАСП": "БЕТАРАСП(x; альфа; бета; [A]; [B])",
  "БЕТА.ОБР": "БЕТА.ОБР(вероятность; альфа; бета; [A]; [B])",
  "БЕТАОБР": "БЕТАОБР(вероятность; альфа; бета; [A]; [B])",
  "ВЕЙБУЛЛ.РАСП": "ВЕЙБУЛЛ.РАСП(x; альфа; бета; интегральная)",
  "ВЕЙБУЛЛ": "ВЕЙБУЛЛ(x; альфа; бета; интегральная)",
  "ЛОГНОРМ.РАСП": "ЛОГНОРМ.РАСП(x; среднее; стандартное_отклонение; интегральная)",
  "ЛОГНОРМРАСП": "ЛОГНОРМРАСП(x; среднее; стандартное_отклонение)",
  "ЛОГНОРМ.ОБР": "ЛОГНОРМ.ОБР(вероятность; среднее; стандартное_отклонение)",
  "ЛОГНОРМОБР": "ЛОГНОРМОБР(вероятность; среднее; стандартное_отклонение)",
  "ГИПЕРГЕОМ.РАСП": "ГИПЕРГЕОМ.РАСП(число_успехов_в_выборке; размер_выборки; число_успехов_в_совокупности; размер_совокупности; интегральная)",
  "ГИПЕРГЕОМЕТ": "ГИПЕРГЕОМЕТ(число_успехов_в_выборке; размер_выборки; число_успехов_в_совокупности; размер_совокупности)",
  "ОТРБИНОМ.РАСП": "ОТРБИНОМ.РАСП(число_неудач; число_успехов; вероятность_успеха; интегральная)",
  "ОТРБИНОМРАСП": "ОТРБИНОМРАСП(число_неудач; число_успехов; вероятность_успеха)",
  "БИНОМ.ОБР": "БИНОМ.ОБР(число_испытаний; вероятность_успеха; альфа)",
  "КРИТБИНОМ": "КРИТБИНОМ(число_испытаний; вероятность_успеха; альфа)",
  "ПРЕДСКАЗ.ETS": "ПРЕДСКАЗ.ETS(целевая_дата; значения; временная_шкала; [сезонность]; [заполнение_данных]; [агрегирование])",
  "ПРЕДСКАЗ.ETS.ДОВИНТЕРВАЛ": "ПРЕДСКАЗ.ETS.ДОВИНТЕРВАЛ(целевая_дата; значения; временная_шкала; [уровень_доверия]; [сезонность]; [заполнение_данных]; [агрегирование])",
  "ПРЕДСКАЗ.ETS.СЕЗОННОСТЬ": "ПРЕДСКАЗ.ETS.СЕЗОННОСТЬ(значения; временная_шкала; [заполнение_данных]; [агрегирование])",
  "ПРЕДСКАЗ.ETS.СТАТ": "ПРЕДСКАЗ.ETS.СТАТ(значения; временная_шкала; тип_статистики; [сезонность]; [заполнение_данных]; [агрегирование])",
  // Wave 2.3 Dynamic Arrays, LAMBDA & TRIMRANGE
  BYROW: "BYROW(array, lambda)",
  BYCOL: "BYCOL(array, lambda)",
  MAKEARRAY: "MAKEARRAY(rows, cols, lambda)",
  ISOMITTED: "ISOMITTED(argument)",
  TRIMRANGE: "TRIMRANGE(range, [trim_rows], [trim_cols])",
  GROUPBY: "GROUPBY(row_fields, values, function, [field_headers], [total_depth], [sort_order], [filter_array], [field_relationship])",
  PIVOTBY: "PIVOTBY(row_fields, col_fields, values, function, [field_headers], [row_total_depth], [row_sort_order], [col_total_depth], [col_sort_order], [filter_array], [relative_to])",
  "УРЕЗДИАПАЗОН": "УРЕЗДИАПАЗОН(диапазон; [trim_rows]; [trim_cols])",
  "ГРУПППО": "ГРУПППО(поля_строк; значения; функция; [заголовки_полей]; [глубина_итогов]; [порядок_сортировки]; [массив_фильтрации]; [связь_полей])",
  "СВОДПО": "СВОДПО(поля_строк; поля_столбцов; значения; функция; [заголовки_полей]; [глубина_итогов_строк]; [сортировка_строк]; [глубина_итогов_столбцов]; [сортировка_столбцов]; [массив_фильтрации]; [относительно])",
  // Wave 2.4 Info, References & Extra Math/Text
  CELL: "CELL(info_type, [reference])",
  INFO: "INFO(type_text)",
  ISREF: "ISREF(value)",
  AREAS: "AREAS(reference)",
  GETPIVOTDATA: "GETPIVOTDATA(data_field, pivot_table, [field1, item1], ...)",
  ERF: "ERF(lower_limit, [upper_limit])",
  "ERF.PRECISE": "ERF.PRECISE(x)",
  ERFC: "ERFC(x)",
  "ERFC.PRECISE": "ERFC.PRECISE(x)",
  ACOT: "ACOT(number)",
  ACOTH: "ACOTH(number)",
  SERIESSUM: "SERIESSUM(x, n, m, coefficients)",
  BAHTTEXT: "BAHTTEXT(number)",
  "ЯЧЕЙКА": "ЯЧЕЙКА(тип_сведений; [ссылка])",
  "ИНФОРМ": "ИНФОРМ(тип_сведений)",
  "ЕССЫЛКА": "ЕССЫЛКА(значение)",
  "ОБЛАСТИ": "ОБЛАСТИ(ссылка)",
  "ПОЛУЧИТЬ.ДАННЫЕ.СВОДНОЙ.ТАБЛИЦЫ": "ПОЛУЧИТЬ.ДАННЫЕ.СВОДНОЙ.ТАБЛИЦЫ(поле_данных; сводная_таблица; [поле1; элемент1]; ...)",
  "ФОШ": "ФОШ(нижн_предел; [верхн_предел])",
  "ФОШ.ТОЧН": "ФОШ.ТОЧН(x)",
  "ДФОШ": "ДФОШ(x)",
  "ДФОШ.ТОЧН": "ДФОШ.ТОЧН(x)",
  "РЯД.СУММ": "РЯД.СУММ(x; n; m; коэффициенты)",
  "БАТТЕКСТ": "БАТТЕКСТ(число)",
  // Wave 2.5 Russian Business & Accounting
  AMOUNTINWORDS: "AMOUNTINWORDS(number, [currency], [kopecks])",
  NUMBERINWORDS: "NUMBERINWORDS(number, [gender])",
  VAT: "VAT(amount, [rate], [included])",
  NETOFVAT: "NETOFVAT(amount, [rate])",
  EXCLVAT: "EXCLVAT(amount, [rate])",
  EXTRACTVAT: "EXTRACTVAT(amount, [rate])",
  ALLOCATE: "ALLOCATE(amount, weights, [precision])",
  CHECKINN: "CHECKINN(inn)",
  CHECKKPP: "CHECKKPP(kpp)",
  CHECKOGRN: "CHECKOGRN(ogrn)",
  CHECKSNILS: "CHECKSNILS(snils)",
  CHECKBIK: "CHECKBIK(bik)",
  CHECKBIC: "CHECKBIC(bik)",
  CHECKACCOUNT: "CHECKACCOUNT(account, bik)",
  "СУММАПРОПИСЬЮ": "СУММАПРОПИСЬЮ(число; [валюта]; [копейки])",
  "ЧИСЛОПРОПИСЬЮ": "ЧИСЛОПРОПИСЬЮ(число; [род])",
  "НДС": "НДС(сумма; [ставка]; [включён])",
  "БЕЗНДС": "БЕЗНДС(сумма; [ставка])",
  "ВЫДЕЛИТЬНДС": "ВЫДЕЛИТЬНДС(сумма; [ставка])",
  "РАСПРЕДЕЛИТЬ": "РАСПРЕДЕЛИТЬ(сумма; веса; [точность])",
  "ИНН.ПРОВЕРКА": "ИНН.ПРОВЕРКА(инн)",
  "ПРОВЕРИТЬИНН": "ПРОВЕРИТЬИНН(инн)",
  "КПП.ПРОВЕРКА": "КПП.ПРОВЕРКА(кпп)",
  "ПРОВЕРИТЬКПП": "ПРОВЕРИТЬКПП(кпп)",
  "ОГРН.ПРОВЕРКА": "ОГРН.ПРОВЕРКА(огрн)",
  "ПРОВЕРИТЬОГРН": "ПРОВЕРИТЬОГРН(огрн)",
  "СНИЛС.ПРОВЕРКА": "СНИЛС.ПРОВЕРКА(снилс)",
  "ПРОВЕРИТЬСНИЛС": "ПРОВЕРИТЬСНИЛС(снилс)",
  "БИК.ПРОВЕРКА": "БИК.ПРОВЕРКА(бик)",
  "ПРОВЕРИТЬБИК": "ПРОВЕРИТЬБИК(бик)",
  "СЧЁТ.ПРОВЕРКА": "СЧЁТ.ПРОВЕРКА(счёт; БИК)",
  "СЧЕТ.ПРОВЕРКА": "СЧЕТ.ПРОВЕРКА(счёт; БИК)",
  "ПРОВЕРИТЬСЧЁТ": "ПРОВЕРИТЬСЧЁТ(счёт; БИК)",
  "ПРОВЕРИТЬСЧЕТ": "ПРОВЕРИТЬСЧЕТ(счёт; БИК)"
};

export function hasFormulaSignature(name: string): boolean {
  return Object.prototype.hasOwnProperty.call(SIGNATURES, name.toUpperCase());
}

export function getFormulaSignature(name: string): string {
  return SIGNATURES[name.toUpperCase()] ?? `${name}(...)`;
}

export function parseSignatureParams(sig: string): string[] {
  const open = sig.indexOf("(");
  const close = sig.lastIndexOf(")");
  if (open < 0 || close <= open) return [];
  const inner = sig.slice(open + 1, close).trim();
  if (!inner) return [];
  return inner
    .split(/[,;]/)
    .map((s) => s.trim())
    .filter((s) => s.length > 0 && s !== "...");
}

export interface FormulaHintParts {
  fnName: string;
  params: string[];
  activeIdx: number;
  separator: string;
}

/**
 * Parses the enclosing function call and counts top-level argument separators so the active
 * parameter can be highlighted in bold green (exact Excel formula bar UX).
 */
export function getActiveFormulaHintParts(input: string, cursorPos: number): FormulaHintParts | null {
  if (!input.startsWith("=")) return null;
  const prefix = input.slice(0, cursorPos);
  let depth = 0;
  let openIdx = -1;
  let argIdx = 0;
  let inStr = false;
  for (let i = prefix.length - 1; i >= 0; i--) {
    const ch = prefix[i];
    if (ch === '"') {
      inStr = !inStr;
      continue;
    }
    if (inStr) continue;
    if (ch === ")") depth++;
    else if (ch === "(") {
      if (depth === 0) {
        openIdx = i;
        break;
      }
      depth--;
    } else if ((ch === "," || ch === ";") && depth === 0) {
      argIdx++;
    }
  }
  if (openIdx <= 0) return null;
  const before = prefix.slice(0, openIdx);
  const match = /([A-Za-zА-Яа-яЁё_][A-Za-zА-Яа-яЁё0-9_.]+)$/.exec(before);
  if (!match?.[1]) return null;
  const fnName = match[1].toUpperCase();
  const sig = SIGNATURES[fnName];
  if (!sig) return null;

  const pOpen = sig.indexOf("(");
  const pClose = sig.lastIndexOf(")");
  if (pOpen < 0 || pClose <= pOpen) return null;
  const sep = sig.includes(";") ? "; " : ", ";
  const params = sig
    .slice(pOpen + 1, pClose)
    .split(/[,;]/)
    .map((s) => s.trim())
    .filter((s) => s.length > 0);

  return {
    fnName: sig.slice(0, pOpen),
    params,
    activeIdx: Math.min(argIdx, Math.max(0, params.length - 1)),
    separator: sep
  };
}
