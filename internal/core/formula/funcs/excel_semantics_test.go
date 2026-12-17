package funcs_test

import (
	"math"
	"strconv"
	"testing"

	"opengrid/internal/core/value"
)

// Operator, coercion, error and array semantics that Excel users rely on.
func TestExcelSemantics(t *testing.T) {
	cases := []struct{ f, want string }{
		{`="a"<"B"`, "TRUE"}, {`="a"="A"`, "TRUE"}, {`="10"<9`, "FALSE"}, {`="a">9`, "TRUE"}, {`=TRUE>5`, "TRUE"}, {`=1=TRUE`, "FALSE"}, {`=""=0`, "FALSE"},
		{`=1+TRUE`, "2"}, {`="3"+4`, "7"}, {`="a"+1`, "#VALUE!"}, {`=TRUE+TRUE`, "2"}, {`=-"3"`, "-3"}, {`=--TRUE`, "1"}, {`=+"a"`, "a"},
		{`=0.1+0.2=0.3`, "TRUE"}, {`=(0.1+0.2)-0.3`, "0"}, {`=1E+308*10`, "#NUM!"}, {`=ABS(-0)`, "0"}, {`=1/3*3=1`, "TRUE"},
		{`=1&2`, "12"}, {`=1.5&""`, "1.5"}, {`=TRUE&"x"`, "TRUEx"}, {`=0.1+0.2&""`, "0.3"}, {`=100000000000000000000&""`, "1E+20"}, {`=1/3&""`, "0.333333333333333"},
		{`=2^-1`, "0.5"}, {`=(-8)^(1/3)`, "#NUM!"}, {`=0^0`, "#NUM!"}, {`=5%%`, "0.0005"}, {`=-5%`, "-0.05"}, {`=2*3%`, "0.06"},
		{`=NA()+1`, "#N/A"}, {`=IFERROR(NA(),1)`, "1"}, {`=ISERR(NA())`, "FALSE"}, {`=ISERR(1/0)`, "TRUE"}, {`=IF(NA(),1,2)`, "#N/A"}, {`=SUM(NA(),1)`, "#N/A"}, {`=#REF!+1`, "#REF!"},
		{`=SUM({1,2,3}*2)`, "12"}, {`=SUM({1,2;3,4}*{1;2})`, "17"}, {`=SUM(--({1,2,3}>1))`, "2"}, {`=SUMPRODUCT(({1,2,3}>1)*{10,20,30})`, "50"}, {`=MAX({1,2;3,4})`, "4"},
		{`=INDEX({1,2;3,4},0,2)`, "2"}, {`=SUM(INDEX({1,2;3,4},0,2))`, "6"}, {`=SUM(SEQUENCE(3)^2)`, "14"}, {`=TEXTJOIN(",",,{"a","b"})`, "a,b"}, {`=ROWS(SEQUENCE(4,2))`, "4"},
		{`=COUNTIF({"apple","Apple","apricot"},"app*")`, "2"}, {`=COUNTIF({1,2,3},"<>2")`, "2"}, {`=COUNTIF({"a","b"},"?")`, "2"}, {`=COUNTIF({"a~*b","axb"},"a~*b")`, "1"}, {`=COUNTIF({1,"1"},1)`, "2"}, {`=COUNTIF({TRUE,1},TRUE)`, "1"},
		{`=SUMIF({"a","b","a"},"a",{1,2,3})`, "4"}, {`=SUMIF({1,2,3},">=2",{10,20,30})`, "50"}, {`=MATCH("b*",{"abc","bcd"},0)`, "2"}, {`=MATCH(5,{1,3,5,7},1)`, "3"}, {`=MATCH(5,{7,5,3,1},-1)`, "2"},
		{`=MATCH(0,{1,2},1)`, "#N/A"}, {`=VLOOKUP("b",{"a",1;"b",2},2,0)`, "2"}, {`=VLOOKUP("B",{"a",1;"b",2},2,0)`, "2"}, {`=VLOOKUP("z",{"a",1},2,0)`, "#N/A"}, {`=VLOOKUP(1,{1,2},3,0)`, "#REF!"},
		{`=XLOOKUP("z",{"a"},{1},"nf")`, "nf"}, {`=XLOOKUP(2,{1,2,3},{"a","b","c"},,1)`, "b"}, {`=XMATCH(2.5,{1,2,3},1)`, "3"}, {`=XMATCH("b",{"a","b"},0)`, "2"},
		{`=LEFT(12345,2)`, "12"}, {`=LEN(123.50)`, "5"}, {`=LEN(TRUE)`, "4"}, {`=LEFT("abc",-1)`, "#VALUE!"}, {`=LEFT("abc",0)`, ""}, {`=MID("abc",5,1)`, ""}, {`=REPT("a",0)`, ""}, {`=SUBSTITUTE("aaa","a","b",5)`, "aaa"},
		{`=UPPER(1)`, "1"}, {`=PROPER("2nd place")`, "2Nd Place"}, {`=TRIM(" a"&CHAR(160)&"b ")`, "a" + " " + "b"}, {`=SUBSTITUTE("a b"," ","")`, "ab"}, {`=TEXT(1234.5,"0.0")&"x"`, "1234.5x"}, {`=TEXT("2024-03-15","dd/mm/yyyy")`, "15/03/2024"},
		{`=TEXTBEFORE("a,b,c",",",-1)`, "a,b"}, {`=TEXTAFTER("a,b,c",",",-1)`, "c"}, {`=TEXTSPLIT("a,b",",")`, "a"}, {`=VALUE(" 12 ")`, "12"}, {`=VALUE("1e3")`, "1000"}, {`=VALUE("$1,000")`, "1000"}, {`=VALUE("(5)")`, "-5"},
		{`=DATE(2024,3,15)+0.5`, "45366.5"}, {`=INT(DATE(2024,3,15)+0.99)`, "45366"}, {`=DATEVALUE("3/15/2024")`, "45366"}, {`=DATEVALUE("2024-03-15 10:00")`, "45366"}, {`=EDATE(DATE(2024,1,31),-1)`, "45291"},
		{`=EOMONTH(DATE(2024,2,1),0)`, "45351"}, {`=WEEKDAY(DATE(2024,3,17))`, "1"}, {`=NETWORKDAYS(DATE(2024,3,1),DATE(2024,3,10))`, "6"}, {`=WORKDAY(DATE(2024,3,1),1)`, "45355"}, {`=DATEDIF(DATE(2024,3,1),DATE(2024,1,1),"D")`, "#NUM!"},
		{`=ROUND(-0.5,0)`, "-1"}, {`=ROUND(0.5,0)`, "1"}, {`=ROUND(1E-20,2)`, "0"}, {`=ROUND(123456789.5,0)`, "123456790"}, {`=ROUND(0.285,2)`, "0.29"}, {`=ROUND(1.255,2)`, "1.26"}, {`=ROUND(-1.255,2)`, "-1.26"}, {`=ROUNDDOWN(2.9999999999999996,0)`, "2"},
		{`=MOD(5.5,2)`, "1.5"}, {`=MOD(-1,3)`, "2"}, {`=INT(0.1*3*10)`, "3"}, {`=CEILING(0.1,0.05)`, "0.1"}, {`=CEILING(-1,2)`, "0"}, {`=CEILING.MATH(-1.5)`, "-1"}, {`=FLOOR.MATH(-1.5)`, "-2"},
		{`=AVERAGE({1,"a",TRUE})`, "1"}, {`=AVERAGEA({1,"a",TRUE})`, "0.666666666666667"}, {`=MAX({1,"9"})`, "1"}, {`=MIN()`, "0"}, {`=COUNT({1,"1",TRUE})`, "1"}, {`=SUM({"1",2})`, "2"}, {`=SUM("1",2)`, "3"},
		{`=MEDIAN({1,"x",3})`, "2"}, {`=LARGE({1,2},3)`, "#NUM!"}, {`=PERCENTILE({1,2,3},2)`, "#NUM!"}, {`=STDEV({1})`, "#DIV/0!"}, {`=RANK(9,{1,2})`, "#N/A"},
		{`=FV(0,10,-100)`, "1000"}, {`=PMT(0,10,1000)`, "-100"}, {`=PV(0.05,0,0)`, "0"}, {`=IRR({1,2,3})`, "#NUM!"}, {`=NPV(0,10,20)`, "30"}, {`=EFFECT(0.1,0)`, "#NUM!"},
		{`=CHOOSE(0,"a")`, "#VALUE!"}, {`=CHOOSE(1.9,"a","b")`, "a"}, {`=IF(0,1)`, "FALSE"}, {`=IF(1,,2)`, "0"}, {`=IFS(FALSE,1)`, "#N/A"}, {`=SWITCH(9,1,"a")`, "#N/A"}, {`=AND()`, "#VALUE!"}, {`=AND("a")`, "#VALUE!"}, {`=OR({0,0,1})`, "TRUE"},
		{`=ISBLANK(A1)`, "TRUE"}, {`=ISNUMBER(A1)`, "FALSE"}, {`=A1+1`, "1"}, {`=A1&"x"`, "x"}, {`=LEN(A1)`, "0"}, {`=COUNTBLANK(A1:A3)`, "3"}, {`=SUM(A1:A3)`, "0"}, {`=AVERAGE(A1:A3)`, "#DIV/0!"}, {`=MAX(A1:A3)`, "0"},
		{`=ROW(A5)`, "5"}, {`=COLUMN(C1)`, "3"}, {`=ROWS(A1:B4)`, "4"}, {`=COLUMNS(A1:C1)`, "3"}, {`=ADDRESS(2,3)`, "$C$2"}, {`=ADDRESS(2,3,4)`, "C2"}, {`=ADDRESS(1,1,1,FALSE)`, "R1C1"}, {`=INDIRECT("A"&1)`, "0"},
	}
	for _, c := range cases {
		got := evalWave17Formula(t, c.f)
		switch got.Kind {
		case value.KindError:
			if got.Err.String() != c.want {
				t.Errorf("%s = %s, want %s", c.f, got.Err.String(), c.want)
			}
		case value.KindNumber:
			w, err := strconv.ParseFloat(c.want, 64)
			if err != nil || math.Abs(got.Num-w) > 1e-9*math.Max(1, math.Abs(w)) {
				t.Errorf("%s = %v, want %s", c.f, got.Num, c.want)
			}
		case value.KindEmpty:
			if c.want != "" && c.want != "0" {
				t.Errorf("%s = empty, want %s", c.f, c.want)
			}
		default:
			if got.DisplayString() != c.want {
				t.Errorf("%s = %q, want %q", c.f, got.DisplayString(), c.want)
			}
		}
	}
}
