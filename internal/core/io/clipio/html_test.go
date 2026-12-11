package clipio

import (
	"testing"

	"opengrid/internal/core/style"
)

// Shape of Excel's CF_HTML clipboard fragment: class rules in <style>, x:num with the exact number.
const excelFragment = `<html xmlns:x="urn:schemas-microsoft-com:office:excel"><head><style>
<!--table
	{mso-displayed-decimal-separator:"\,";}
.xl65
	{font-weight:700;
	background:#FFFF00;
	mso-pattern:black none;
	border:.5pt solid windowtext;}
.xl66
	{mso-number-format:"\#\,\#\#0\.00\\ \0022₽\0022";
	text-align:right;}
.xl67
	{color:red;
	font-style:italic;
	font-size:14.0pt;
	font-family:"Times New Roman", serif;}
-->
</style></head><body>
<table border=0 cellpadding=0 cellspacing=0>
 <tr height=20>
  <td class=xl65 colspan=2>Альфа</td>
  <td class=xl67>Бета<br>Гамма</td>
 </tr>
 <tr height=20>
  <td class=xl66 align=right x:num="1234.5">1 234,50 ₽</td>
  <td x:num>42</td>
  <td x:fmla="=A2*2" x:num="2469">2469</td>
 </tr>
</table></body></html>`

// Shape of Google Sheets' clipboard HTML: inline styles and data-sheets-value.
const googleFragment = `<meta charset="utf-8"><google-sheets-html-origin><table xmlns="http://www.w3.org/1999/xhtml" cellspacing="0" cellpadding="0" dir="ltr" border="1"><tbody>
<tr style="height:21px;"><td style="overflow:hidden;padding:2px 3px;vertical-align:bottom;background-color:#d9ead3;font-weight:bold;text-decoration:underline line-through;">Дельта</td>
<td style="overflow:hidden;padding:2px 3px;vertical-align:bottom;text-align:right;color:rgb(255, 0, 0);" data-sheets-value="{&quot;1&quot;:3,&quot;3&quot;:0.25}" data-sheets-numberformat="{&quot;1&quot;:3}">25%</td></tr>
</tbody></table>`

func TestParseExcelClipboardHTML(t *testing.T) {
	tb, ok, err := ParseHTMLTable(excelFragment)
	if err != nil || !ok {
		t.Fatalf("ok=%v err=%v", ok, err)
	}
	if len(tb.Cells) != 2 {
		t.Fatalf("rows %d", len(tb.Cells))
	}
	a1 := tb.Cells[0][0]
	if a1.Raw != "Альфа" || !a1.Style.Font.Bold || a1.Style.FillColor != "#FFFF00" || a1.ColSpan != 2 {
		t.Fatalf("A1 %+v", a1)
	}
	if a1.Style.Borders.Top.Line != style.BorderThin || a1.Style.Borders.Left.Line != style.BorderThin {
		t.Fatalf("A1 borders %+v", a1.Style.Borders)
	}
	if tb.Cells[0][1] != nil || len(tb.Merges) != 1 || tb.Merges[0] != [4]int{0, 0, 1, 2} {
		t.Fatalf("merge %+v %+v", tb.Cells[0][1], tb.Merges)
	}
	c1 := tb.Cells[0][2]
	if c1.Raw != "Бета\nГамма" || !c1.Style.Align.WrapText || c1.Style.Font.Color != "#FF0000" ||
		!c1.Style.Font.Italic || c1.Style.Font.Size != 14 || c1.Style.Font.Family != "Times New Roman" {
		t.Fatalf("C1 %+v", c1)
	}
	a2 := tb.Cells[1][0]
	if a2.Raw != "1234.5" || a2.Style.NumFmt != `#,##0.00\ "₽"` || a2.Style.Align.Horizontal != style.HAlignRight {
		t.Fatalf("A2 %+v numfmt %q", a2, a2.Style.NumFmt)
	}
	if b2 := tb.Cells[1][1]; b2.Raw != "42" {
		t.Fatalf("B2 %q", b2.Raw)
	}
	if c2 := tb.Cells[1][2]; c2.Raw != "=A2*2" {
		t.Fatalf("C2 %q", c2.Raw)
	}
}

func TestParseGoogleSheetsClipboardHTML(t *testing.T) {
	tb, ok, err := ParseHTMLTable(googleFragment)
	if err != nil || !ok {
		t.Fatalf("ok=%v err=%v", ok, err)
	}
	a := tb.Cells[0][0]
	if a.Raw != "Дельта" || !a.Style.Font.Bold || !a.Style.Font.Underline || !a.Style.Font.Strikethrough ||
		a.Style.FillColor != "#D9EAD3" || a.Style.Align.Vertical != style.VAlignBottom {
		t.Fatalf("A %+v", a)
	}
	b := tb.Cells[0][1]
	if b.Raw != "0.25" || b.Style.Font.Color != "#FF0000" {
		t.Fatalf("B %+v", b)
	}
}

func TestParseHTMLWithoutTable(t *testing.T) {
	if _, ok, err := ParseHTMLTable("<p>Просто <b>текст</b></p>"); ok || err != nil {
		t.Fatalf("ok=%v err=%v", ok, err)
	}
}
