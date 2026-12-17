package xlsxio

import (
	"strconv"
	"strings"

	"github.com/xuri/excelize/v2"

	"opengrid/internal/core/coord"
	"opengrid/internal/core/workbook"
)

// applyImportedValidation maps one <dataValidation> element onto a ValidationRule.
// Unsupported constraints leave Kind empty so the caller skips the rule.
func applyImportedValidation(v *workbook.ValidationRule, typ, operator, formula1, formula2 string) {
	f1 := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(formula1), "="))
	f2 := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(formula2), "="))
	switch strings.ToLower(strings.TrimSpace(typ)) {
	case "list":
		if len(f1) >= 2 && strings.HasPrefix(f1, `"`) && strings.HasSuffix(f1, `"`) {
			v.Kind = workbook.ValList
			for _, part := range strings.Split(f1[1:len(f1)-1], ",") {
				if opt := strings.TrimSpace(part); opt != "" {
					v.Options = append(v.Options, opt)
				}
			}
			return
		}
		if sheetName, rg, err := splitSheetRef(f1); err == nil {
			rg := rg.Normalize()
			v.Kind = workbook.ValRange
			v.SourceRange = &rg
			// Sheet IDs are not known while sheets are parsed concurrently or out of order;
			// the raw name is resolved to an ID by resolveValidationSources afterwards.
			v.SourceSheetID = sheetName
		}
	case "decimal", "whole":
		if operator == "" || strings.EqualFold(operator, "between") {
			minV, err1 := strconv.ParseFloat(f1, 64)
			maxV, err2 := strconv.ParseFloat(f2, 64)
			if err1 == nil && err2 == nil && strings.EqualFold(typ, "decimal") {
				v.Kind = workbook.ValNumberBetween
				v.Min, v.Max = minV, maxV
				return
			}
		}
		v.Kind = workbook.ValDecimal
		if strings.EqualFold(typ, "whole") {
			v.Kind = workbook.ValWhole
		}
		v.Operator, v.Formula1, v.Formula2 = operator, f1, f2
	case "", "none":
		v.Kind = workbook.ValAny
	case "date":
		v.Kind, v.Operator, v.Formula1, v.Formula2 = workbook.ValDate, operator, f1, f2
	case "time":
		v.Kind, v.Operator, v.Formula1, v.Formula2 = workbook.ValTime, operator, f1, f2
	case "custom":
		v.Kind, v.Formula1 = workbook.ValCustom, f1
	case "textlength":
		if strings.EqualFold(operator, "lessThanOrEqual") {
			if n, err := strconv.ParseFloat(f1, 64); err == nil {
				v.Kind = workbook.ValTextLenMax
				v.Max = n
				return
			}
		}
		v.Kind, v.Operator, v.Formula1, v.Formula2 = workbook.ValTextLength, operator, f1, f2
	}
}

// resolveValidationSources turns cross-sheet validation source names collected during the
// concurrent sheet pass into stable sheet IDs (and drops sources that do not exist).
func resolveValidationSources(wb *workbook.Workbook) {
	for _, sh := range wb.Sheets {
		for i := range sh.Validations {
			vr := &sh.Validations[i]
			if vr.Kind != workbook.ValRange || vr.SourceRange == nil {
				continue
			}
			name := strings.TrimSpace(vr.SourceSheetID)
			if name == "" || strings.EqualFold(name, sh.Name) {
				vr.SourceSheetID = ""
				continue
			}
			if src, err := wb.SheetByID(name); err == nil {
				vr.SourceSheetID = src.ID
				continue
			}
			if src, err := wb.SheetByName(name); err == nil {
				vr.SourceSheetID = src.ID
				continue
			}
			// Unknown sheet: keep the rule but drop the unusable source range.
			vr.Kind = workbook.ValList
			vr.SourceRange = nil
			vr.SourceSheetID = ""
		}
	}
}

// exportValidations writes every supported validation kind, including list sources on other
// sheets and error/prompt messages, into the excelize worksheet.
func exportValidations(f *excelize.File, wb *workbook.Workbook, sh *workbook.Sheet) {
	for _, vr := range sh.Validations {
		rg := vr.Range.Normalize()
		dv := excelize.NewDataValidation(vr.AllowBlank)
		dv.Sqref = rg.String()
		switch vr.Kind {
		case workbook.ValList:
			if err := dv.SetDropList(vr.Options); err != nil {
				continue
			}
		case workbook.ValRange:
			if vr.SourceRange == nil {
				continue
			}
			srcName := sh.Name
			if vr.SourceSheetID != "" {
				if src, err := wb.SheetByID(vr.SourceSheetID); err == nil {
					srcName = src.Name
				}
			}
			dv.SetSqrefDropList(coord.QuoteSheetName(srcName) + "!" + vr.SourceRange.Normalize().String())
		case workbook.ValNumberBetween:
			if err := dv.SetRange(vr.Min, vr.Max, excelize.DataValidationTypeDecimal, excelize.DataValidationOperatorBetween); err != nil {
				continue
			}
		case workbook.ValTextLenMax:
			dv.Type = "textLength"
			dv.Operator = "lessThanOrEqual"
			dv.Formula1 = strconv.FormatFloat(vr.Max, 'g', -1, 64)
		case workbook.ValWhole, workbook.ValDecimal, workbook.ValDate, workbook.ValTime, workbook.ValTextLength:
			dv.Type = map[workbook.ValidationKind]string{
				workbook.ValWhole: "whole", workbook.ValDecimal: "decimal", workbook.ValDate: "date",
				workbook.ValTime: "time", workbook.ValTextLength: "textLength",
			}[vr.Kind]
			if vr.Operator != "" && !strings.EqualFold(vr.Operator, "between") {
				dv.Operator = vr.Operator
			}
			dv.Formula1 = vr.Formula1
			dv.Formula2 = vr.Formula2
		case workbook.ValCustom:
			dv.Type = "custom"
			dv.Formula1 = vr.Formula1
		case workbook.ValAny:
			if vr.InputMessage == "" && vr.InputTitle == "" {
				continue
			}
		default:
			continue
		}
		if vr.InputMessage != "" || vr.InputTitle != "" {
			dv.SetInput(vr.InputTitle, vr.InputMessage)
		}
		if vr.HideDropdown {
			dv.ShowDropDown = true // OOXML: showDropDown="1" HIDES the in-cell arrow
		}
		if vr.NoErrorAlert {
			dv.ShowErrorMessage = false
		} else {
			style := excelize.DataValidationErrorStyleStop
			switch {
			case vr.AlertStyle == "warning" || (vr.AlertStyle == "" && !vr.Strict):
				style = excelize.DataValidationErrorStyleWarning
			case vr.AlertStyle == "information":
				style = excelize.DataValidationErrorStyleInformation
			}
			title := vr.ErrorTitle
			msg := vr.ErrorMessage
			if title != "" || msg != "" || style != excelize.DataValidationErrorStyleStop {
				dv.SetError(style, title, msg)
			}
		}
		_ = f.AddDataValidation(sh.Name, dv)
	}
}
