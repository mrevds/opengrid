package workbook

import "opengrid/internal/core/coord"

// Scenario is a named set of values for the changing cells of a sheet (Data → What-If Analysis →
// Scenario Manager). Values are kept as raw input text, as Excel stores them in <inputCells val>.
type Scenario struct {
	Name    string         `json:"name"`
	Comment string         `json:"comment,omitempty"`
	Cells   []ScenarioCell `json:"cells"`
}

// ScenarioCell is one changing cell and the value the scenario puts into it.
type ScenarioCell struct {
	Ref   coord.CellRef `json:"ref"`
	Value string        `json:"value"`
}

// CloneScenarios deep-copies a slice of scenarios.
func CloneScenarios(src []Scenario) []Scenario {
	if src == nil {
		return nil
	}
	out := make([]Scenario, len(src))
	for i, s := range src {
		s.Cells = append([]ScenarioCell(nil), s.Cells...)
		out[i] = s
	}
	return out
}
