package csvio

import (
	"bytes"
	"testing"
)

// FuzzCSVReadAndWizard verifies that CSV auto-detection, preview, and parsing never panic on arbitrary input.
func FuzzCSVReadAndWizard(f *testing.F) {
	f.Add([]byte("ИНН;Контрагент;Сумма\n0077012345;\"ООО \"\"Ромашка\"\"\";12500,50\n"))
	f.Add([]byte("a,b,c\r\n1,2,3\r\n\"unclosed quote"))
	f.Add([]byte("\xEF\xBB\xBFcol1\tcol2\n\x00\xff\xfe\n"))
	f.Add([]byte{})

	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) > 512*1024 {
			return
		}
		_, _ = Read(bytes.NewReader(data), ReadOptions{SheetName: "Fuzz"})
		_, _ = Preview(data, WizardOptions{
			Encoding:   EncodingAuto,
			DecimalSep: 0,
			HasHeader:  true,
		}, 15)
	})
}
