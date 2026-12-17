/**
 * Single source of truth for the Formulas tab Function Library categories and English descriptions.
 * Every function listed here MUST have a signature in FormulaSignatures.ts (enforced by vitest).
 */

export interface FormulaCatalogItem {
  /** Canonical function name in the engine. */
  name: string;
  /** Concise description for category menus and the Function Wizard search. */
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
    label: "Financial",
    items: [
      { name: "PMT", desc: "Periodic payment for a loan" },
      { name: "FV", desc: "Future value of an investment" },
      { name: "PV", desc: "Present value of an investment" },
      { name: "NPV", desc: "Net present value of cash flows" },
      { name: "XNPV", desc: "Net present value for irregular dates" },
      { name: "IRR", desc: "Internal rate of return" },
      { name: "XIRR", desc: "Internal rate of return for irregular dates" },
      { name: "RATE", desc: "Interest rate per period" },
      { name: "NPER", desc: "Number of payment periods" },
      { name: "IPMT", desc: "Interest payment for a given period" },
      { name: "PPMT", desc: "Principal payment for a given period" },
      { name: "ISPMT", desc: "Interest paid during a specific period" },
      { name: "PDURATION", desc: "Number of periods to reach a target value" },
      { name: "RRI", desc: "Equivalent interest rate for growth" },
      { name: "SLN", desc: "Straight-line depreciation for one period" },
      { name: "DB", desc: "Fixed-declining balance depreciation" },
      { name: "VDB", desc: "Variable-declining balance depreciation" },
      { name: "AMORLINC", desc: "Linear depreciation for each accounting period" },
      { name: "AMORDEGRC", desc: "Degressive depreciation using life coefficient" },
      { name: "PRICE", desc: "Price per $100 face value of a bond" },
      { name: "YIELD", desc: "Yield of a security that pays periodic interest" },
      { name: "ODDFPRICE", desc: "Price of a security with an odd first period" },
      { name: "ODDFYIELD", desc: "Yield of a security with an odd first period" },
      { name: "ODDLPRICE", desc: "Price of a security with an odd last period" },
      { name: "ODDLYIELD", desc: "Yield of a security with an odd last period" },
      { name: "DURATION", desc: "Macauley duration of a bond" },
      { name: "MDURATION", desc: "Modified Macauley duration of a bond" },
      { name: "ACCRINT", desc: "Accrued interest for a periodic-interest bond" },
      { name: "ACCRINTM", desc: "Accrued interest paid at maturity" },
      { name: "COUPNUM", desc: "Number of coupons payable until maturity" },
      { name: "COUPDAYBS", desc: "Days from coupon period start to settlement" },
      { name: "COUPDAYS", desc: "Days in the coupon period containing settlement" },
      { name: "PRICEDISC", desc: "Price per $100 face value of a discounted security" },
      { name: "YIELDDISC", desc: "Annual yield for a discounted security" },
      { name: "RECEIVED", desc: "Amount received at maturity for an invested security" },
      { name: "TBILLPRICE", desc: "Price per $100 face value of a Treasury bill" },
      { name: "TBILLYIELD", desc: "Yield for a Treasury bill" },
      { name: "DOLLARDE", desc: "Convert fractional dollar price to decimal" },
      { name: "DOLLARFR", desc: "Convert decimal dollar price to fractional" }
    ]
  },
  {
    id: "logical",
    label: "Logical",
    items: [
      { name: "IF", desc: "Return one value if true, another if false" },
      { name: "IFS", desc: "Check multiple conditions without nested IFs" },
      { name: "IFERROR", desc: "Return fallback value if formula evaluates to an error" },
      { name: "IFNA", desc: "Return fallback value if result is #N/A" },
      { name: "SWITCH", desc: "Match an expression against a list of values" },
      { name: "AND", desc: "TRUE if all arguments are true" },
      { name: "OR", desc: "TRUE if any argument is true" },
      { name: "NOT", desc: "Reverse the logic of an argument" },
      { name: "XOR", desc: "Logical exclusive OR" },
      { name: "LET", desc: "Assign names to calculation results inside a formula" },
      { name: "LAMBDA", desc: "Create a custom reusable function in a cell" },
      { name: "ISOMITTED", desc: "Check whether a LAMBDA argument was omitted" }
    ]
  },
  {
    id: "text",
    label: "Text",
    items: [
      { name: "TEXTJOIN", desc: "Join text from multiple ranges with a delimiter" },
      { name: "TEXTSPLIT", desc: "Split text strings by column and row delimiters" },
      { name: "FILTERXML", desc: "Extract data from XML text using an XPath expression" },
      { name: "EUROCONVERT", desc: "Convert between euro and the former euro-zone currencies" },
      { name: "CONCAT", desc: "Combine text from multiple ranges or strings" },
      { name: "LEFT", desc: "First characters from the start of a text string" },
      { name: "RIGHT", desc: "Last characters from the end of a text string" },
      { name: "MID", desc: "Characters from the middle of a text string" },
      { name: "LEN", desc: "Number of characters in a text string" },
      { name: "TRIM", desc: "Remove extra spaces from text" },
      { name: "LOWER", desc: "Convert text to lowercase" },
      { name: "UPPER", desc: "Convert text to uppercase" },
      { name: "SUBSTITUTE", desc: "Replace existing text with new text" },
      { name: "FIND", desc: "Find one text string within another (case-sensitive)" },
      { name: "SEARCH", desc: "Find text within another (case-insensitive, wildcards)" },
      { name: "TEXT", desc: "Format a number or date as text" },
      { name: "VALUE", desc: "Convert a text string representing a number to a number" },
      { name: "REGEXTEST", desc: "Test whether text matches a regular expression" },
      { name: "REGEXEXTRACT", desc: "Extract substrings matching a regular expression" },
      { name: "REGEXREPLACE", desc: "Replace text matching a regular expression" },
      { name: "LENB", desc: "Number of bytes used to represent characters in a text string" },
      { name: "LEFTB", desc: "First characters from a text string, based on byte count" },
      { name: "RIGHTB", desc: "Last characters from a text string, based on byte count" },
      { name: "MIDB", desc: "Characters from the middle of a text string, based on byte position and count" },
      { name: "FINDB", desc: "Byte position of one text string within another (case-sensitive)" },
      { name: "SEARCHB", desc: "Byte position of text within another (case-insensitive, wildcards)" },
      { name: "REPLACEB", desc: "Replace part of a text string based on byte position and count" },
      { name: "ASC", desc: "Convert fullwidth letters and katakana to halfwidth characters" },
      { name: "JIS", desc: "Convert halfwidth letters and katakana to fullwidth characters" },
      { name: "DBCS", desc: "Convert halfwidth letters and katakana to fullwidth characters" },
      { name: "PHONETIC", desc: "Extract phonetic text characters from a cell reference" }
    ]
  },
  {
    id: "datetime",
    label: "Date & Time",
    items: [
      { name: "DATE", desc: "Build a date from year, month, and day" },
      { name: "TODAY", desc: "Current date serial number" },
      { name: "NOW", desc: "Current date and time serial number" },
      { name: "YEAR", desc: "Year of a date" },
      { name: "MONTH", desc: "Month of a date (1–12)" },
      { name: "DAY", desc: "Day of the month (1–31)" },
      { name: "EOMONTH", desc: "Last day of the month N months away" },
      { name: "DATEDIF", desc: "Difference between two dates in days, months, or years" },
      { name: "NETWORKDAYS", desc: "Number of whole working days between two dates" },
      { name: "WORKDAY", desc: "Date after a specified number of working days" },
      { name: "YEARFRAC", desc: "Fraction of the year between two dates" }
    ]
  },
  {
    id: "lookup",
    label: "Lookup & Reference",
    items: [
      { name: "XLOOKUP", desc: "Modern lookup across rows or columns" },
      { name: "VLOOKUP", desc: "Vertical lookup in the first column of a table" },
      { name: "HLOOKUP", desc: "Horizontal lookup in the top row of a table" },
      { name: "INDEX", desc: "Value at a given row and column in a range" },
      { name: "MATCH", desc: "Position of an item in a range" },
      { name: "XMATCH", desc: "Extended relative position search" },
      { name: "FILTER", desc: "Filter a range based on criteria" },
      { name: "SORT", desc: "Sort a range or array dynamically" },
      { name: "SORTBY", desc: "Sort a range by values in another range" },
      { name: "UNIQUE", desc: "Unique values or rows from a range" },
      { name: "GROUPBY", desc: "Group and aggregate data by row fields" },
      { name: "PIVOTBY", desc: "Cross-tabulate and aggregate data with a formula" },
      { name: "TRIMRANGE", desc: "Trim empty outer rows and columns from a range" },
      { name: "SEQUENCE", desc: "Generate a sequence of numbers" },
      { name: "VSTACK", desc: "Append arrays vertically" },
      { name: "HSTACK", desc: "Append arrays horizontally" },
      { name: "TAKE", desc: "Return specified rows or columns from the start or end" },
      { name: "DROP", desc: "Exclude specified rows or columns from the start or end" },
      { name: "TRANSPOSE", desc: "Swap rows and columns of an array" },
      { name: "OFFSET", desc: "Reference offset from a cell or range" },
      { name: "INDIRECT", desc: "Reference specified by a text string" },
      { name: "CHOOSE", desc: "Choose a value from a list by index" },
      { name: "GETPIVOTDATA", desc: "Extract a summary value from a PivotTable" },
      { name: "AREAS", desc: "Number of areas in a reference" },
      { name: "BYROW", desc: "Apply a LAMBDA to each row of an array" },
      { name: "BYCOL", desc: "Apply a LAMBDA to each column of an array" },
      { name: "MAKEARRAY", desc: "Create a calculated array of specified dimensions" },
      { name: "MAP", desc: "Map each value in arrays using a LAMBDA" },
      { name: "REDUCE", desc: "Reduce an array to an accumulated value" },
      { name: "SCAN", desc: "Scan an array and return intermediate values" }
    ]
  },
  {
    id: "math",
    label: "Math & Trig",
    items: [
      { name: "SUM", desc: "Sum of numbers and ranges" },
      { name: "SUMIF", desc: "Sum cells matching a single condition" },
      { name: "SUMIFS", desc: "Sum cells matching multiple criteria" },
      { name: "SUMPRODUCT", desc: "Sum of products of corresponding array elements" },
      { name: "SUBTOTAL", desc: "Subtotal ignoring hidden rows and nested subtotals" },
      { name: "ROUND", desc: "Round a number to a specified number of digits" },
      { name: "ROUNDUP", desc: "Round a number up, away from zero" },
      { name: "ROUNDDOWN", desc: "Round a number down, toward zero" },
      { name: "ABS", desc: "Absolute value of a number" },
      { name: "SQRT", desc: "Positive square root" },
      { name: "POWER", desc: "Raise a number to a power" },
      { name: "MOD", desc: "Remainder after division" },
      { name: "INT", desc: "Round down to the nearest integer" },
      { name: "SERIESSUM", desc: "Sum of a power series" },
      { name: "ACOT", desc: "Inverse cotangent of a number" },
      { name: "ERF", desc: "Error function integrated between limits" },
      { name: "COMPLEX", desc: "Convert real and imaginary coefficients into a complex number" },
      { name: "IMREAL", desc: "Real coefficient of a complex number" },
      { name: "IMAGINARY", desc: "Imaginary coefficient of a complex number" },
      { name: "IMABS", desc: "Absolute value (modulus) of a complex number" },
      { name: "IMARGUMENT", desc: "Argument theta (angle in radians) of a complex number" },
      { name: "IMCONJUGATE", desc: "Complex conjugate of a complex number" },
      { name: "IMSUM", desc: "Sum of complex numbers" },
      { name: "IMSUB", desc: "Difference of two complex numbers" },
      { name: "IMPRODUCT", desc: "Product of complex numbers" },
      { name: "IMDIV", desc: "Quotient of two complex numbers" },
      { name: "IMPOWER", desc: "Complex number raised to a power" },
      { name: "IMSQRT", desc: "Square root of a complex number" },
      { name: "IMEXP", desc: "Exponential of a complex number" },
      { name: "IMLN", desc: "Natural logarithm of a complex number" },
      { name: "IMLOG10", desc: "Base-10 logarithm of a complex number" },
      { name: "IMLOG2", desc: "Base-2 logarithm of a complex number" },
      { name: "IMSIN", desc: "Sine of a complex number" },
      { name: "IMCOS", desc: "Cosine of a complex number" },
      { name: "IMTAN", desc: "Tangent of a complex number" },
      { name: "IMCSC", desc: "Cosecant of a complex number" },
      { name: "IMSEC", desc: "Secant of a complex number" },
      { name: "IMCOT", desc: "Cotangent of a complex number" },
      { name: "IMSINH", desc: "Hyperbolic sine of a complex number" },
      { name: "IMCOSH", desc: "Hyperbolic cosine of a complex number" },
      { name: "IMCSCH", desc: "Hyperbolic cosecant of a complex number" },
      { name: "IMSECH", desc: "Hyperbolic secant of a complex number" }
    ]
  },
  {
    id: "stats",
    label: "Statistical",
    items: [
      { name: "AVERAGE", desc: "Arithmetic mean of arguments" },
      { name: "AVERAGEIF", desc: "Average of cells matching one condition" },
      { name: "AVERAGEIFS", desc: "Average of cells matching multiple criteria" },
      { name: "AVERAGEA", desc: "Average including text and logical values" },
      { name: "COUNT", desc: "Count cells containing numbers" },
      { name: "COUNTA", desc: "Count non-empty cells" },
      { name: "COUNTIF", desc: "Count cells matching a condition" },
      { name: "COUNTIFS", desc: "Count cells matching multiple criteria" },
      { name: "MIN", desc: "Smallest numeric value" },
      { name: "MAX", desc: "Largest numeric value" },
      { name: "MEDIAN", desc: "Median of the given numbers" },
      { name: "STDEV", desc: "Sample standard deviation" },
      { name: "CORREL", desc: "Pearson correlation coefficient" },
      { name: "PERCENTILE", desc: "k-th percentile of values in a range" },
      { name: "PERCENTRANK.INC", desc: "Percentage rank of a value in a dataset" },
      { name: "RANK", desc: "Rank of a number in a list" },
      { name: "LINEST", desc: "Linear regression statistics (OLS, standard errors)" },
      { name: "FORECAST", desc: "Linear forecast along a trend" },
      { name: "FORECAST.ETS", desc: "Seasonal forecast using AAA exponential smoothing" },
      { name: "STEYX", desc: "Standard error of predicted y for each x" },
      { name: "Z.TEST", desc: "One-tailed p-value of a z-test" },
      { name: "F.DIST", desc: "F probability distribution" },
      { name: "CHISQ.DIST", desc: "Chi-squared probability distribution" },
      { name: "POISSON.DIST", desc: "Poisson probability distribution" },
      { name: "GAMMA.DIST", desc: "Gamma probability distribution" },
      { name: "BETA.DIST", desc: "Beta probability distribution" },
      { name: "WEIBULL.DIST", desc: "Weibull probability distribution" },
      { name: "LOGNORM.DIST", desc: "Log-normal probability distribution" },
      { name: "GAUSS", desc: "Probability that a standard normal variable falls between 0 and z" },
      { name: "PHI", desc: "Density function value for a standard normal distribution" }
    ]
  },
  {
    id: "other",
    label: "Other",
    items: [
      { name: "ALLOCATE", desc: "Allocate an amount proportionally by weights without rounding loss" },
      { name: "CELL", desc: "Information about cell address, format, or type" },
      { name: "INFO", desc: "Information about the operating environment" },
      { name: "ISREF", desc: "Check whether a value is a cell reference" },
      { name: "FORMULATEXT", desc: "Formula text of the referenced cell" },
      { name: "ISBLANK", desc: "Check whether a cell is empty" },
      { name: "ISERROR", desc: "Check whether a value is any error" },
      { name: "ISNUMBER", desc: "Check whether a value is a number" },
      { name: "PY", desc: "Evaluate a local Python expression or script (requires Options -> Formulas -> Allow local PY())." }
    ]
  }
];

const DESC_MAP = new Map<string, string>();
for (const cat of FORMULA_CATEGORIES) {
  for (const item of cat.items) {
    DESC_MAP.set(item.name.toUpperCase(), item.desc);
  }
}

export function getFormulaDescription(name: string): string {
  return DESC_MAP.get(name.toUpperCase()) ?? "";
}
