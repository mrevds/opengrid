package workbook

// QueryStep defines one transformation step in a repeatable Power Query pipeline.
type QueryStep struct {
	Kind       string   `json:"kind"`                 // "filter", "select_cols", "sort", "dedup", "unpivot", "join", "group", "column_types", "computed_col"
	Column     string   `json:"column,omitempty"`     // target header name
	Operator   string   `json:"operator,omitempty"`   // "=", "!=", ">", ">=", "<", "<=", "contains", "not_contains", "is_empty", "not_empty"
	Value      string   `json:"value,omitempty"`      // comparison value or target type ("number", "text", "date", "bool")
	Columns    []string `json:"columns,omitempty"`    // selected/key columns
	Desc       bool     `json:"desc,omitempty"`       // sort direction
	IDCols     int      `json:"idCols,omitempty"`     // for unpivot
	RightSheet string   `json:"rightSheet,omitempty"` // for join
	LeftKey    string   `json:"leftKey,omitempty"`    // for join
	RightKey   string   `json:"rightKey,omitempty"`   // for join
	JoinType   string   `json:"joinType,omitempty"`   // "inner", "left"
	GroupCol   string   `json:"groupCol,omitempty"`   // for group
	AggCol     string   `json:"aggCol,omitempty"`     // for group
	AggFunc    string   `json:"aggFunc,omitempty"`    // "SUM", "COUNT", "AVERAGE", "MIN", "MAX"
	NewCol     string   `json:"newCol,omitempty"`     // for computed_col
	Expr       string   `json:"expr,omitempty"`       // for computed_col (e.g. "Revenue - Cost")
}

// PowerQuery persists a named repeatable data pipeline attached to a workbook.
type PowerQuery struct {
	ID          string      `json:"id"`
	Name        string      `json:"name"`
	SourceSheet string      `json:"sourceSheet,omitempty"`
	SourceTable string      `json:"sourceTable,omitempty"`
	SourceRange string      `json:"sourceRange,omitempty"`
	TargetSheet string      `json:"targetSheet,omitempty"`
	Steps       []QueryStep `json:"steps"`
}

// ClonePowerQueries returns a deep copy of queries.
func ClonePowerQueries(src []PowerQuery) []PowerQuery {
	if len(src) == 0 {
		return nil
	}
	out := make([]PowerQuery, len(src))
	for i, q := range src {
		out[i] = q
		if len(q.Steps) > 0 {
			out[i].Steps = make([]QueryStep, len(q.Steps))
			for j, st := range q.Steps {
				out[i].Steps[j] = st
				if len(st.Columns) > 0 {
					out[i].Steps[j].Columns = append([]string(nil), st.Columns...)
				}
			}
		}
	}
	return out
}
