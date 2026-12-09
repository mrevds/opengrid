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
  "ФИЛЬТР": "ФИЛЬТР(массив; включить; [если_пусто])"
};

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
