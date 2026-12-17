package analysis

import (
	"fmt"
	"strconv"
	"strings"

	"opengrid/internal/core/command"
	"opengrid/internal/core/coord"
	"opengrid/internal/core/workbook"
)

const maxScriptSteps = 10_000

// ScriptOutput summarizes a sandboxed automation macro run.
type ScriptOutput struct {
	CommandsApplied int      `json:"commandsApplied"`
	Logs            []string `json:"logs"`
}

// CompileMacro parses a safe, sandboxed OpenGrid automation script into a single undoable BatchCommand.
// Supported statements (no filesystem or network access):
//   - # comment
//   - SET <A1> = <value or =formula>
//   - CLEAR <A1:B10>
//   - FOR <var> = <start> TO <end> ... END
//   - LOG <text>
func CompileMacro(sheetID, source string) (*command.BatchCommand, []string, error) {
	lines := strings.Split(source, "\n")
	var cmds []command.Command
	var logs []string
	steps := 0

	var execBlock func(startIdx, endIdx int, vars map[string]int) error
	execBlock = func(startIdx, endIdx int, vars map[string]int) error {
		for i := startIdx; i < endIdx; i++ {
			steps++
			if steps > maxScriptSteps {
				return fmt.Errorf("script: exceeded max step limit (%d)", maxScriptSteps)
			}
			line := strings.TrimSpace(lines[i])
			if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, "//") {
				continue
			}

			expanded := expandVars(line, vars)
			upper := strings.ToUpper(expanded)

			switch {
			case strings.HasPrefix(upper, "FOR "):
				// FOR i = 1 TO 10
				endBlock := findMatchingEnd(lines, i, endIdx)
				if endBlock < 0 {
					return fmt.Errorf("script: line %d: missing matching END", i+1)
				}
				varName, from, to, err := parseForHeader(expanded)
				if err != nil {
					return fmt.Errorf("script: line %d: %w", i+1, err)
				}
				for v := from; v <= to; v++ {
					vars[varName] = v
					if err := execBlock(i+1, endBlock, vars); err != nil {
						return err
					}
				}
				delete(vars, varName)
				i = endBlock

			case strings.HasPrefix(upper, "SET "):
				rest := strings.TrimSpace(expanded[4:])
				addrStr, valStr, ok := strings.Cut(rest, "=")
				if !ok {
					return fmt.Errorf("script: line %d: expected SET <A1> = <value>", i+1)
				}
				ref, err := coord.ParseA1(strings.TrimSpace(addrStr))
				if err != nil {
					return fmt.Errorf("script: line %d: %w", i+1, err)
				}
				cmds = append(cmds, &command.SetCellInputCommand{
					SheetID: sheetID,
					Ref:     ref,
					Raw:     strings.TrimSpace(valStr),
				})

			case strings.HasPrefix(upper, "CLEAR "):
				rgStr := strings.TrimSpace(expanded[6:])
				rg, err := coord.ParseRangeA1(rgStr)
				if err != nil {
					return fmt.Errorf("script: line %d: %w", i+1, err)
				}
				cmds = append(cmds, &command.ClearRangeCommand{
					SheetID: sheetID,
					Range:   rg,
				})

			case strings.HasPrefix(upper, "LOG "):
				logs = append(logs, strings.TrimSpace(expanded[4:]))

			default:
				return fmt.Errorf("script: line %d: unknown statement %q", i+1, line)
			}
		}
		return nil
	}

	if err := execBlock(0, len(lines), make(map[string]int)); err != nil {
		return nil, nil, err
	}

	return &command.BatchCommand{
		Name:     "Run Macro",
		Commands: cmds,
	}, logs, nil
}

// RunMacro compiles and executes source against wb through hist so the entire macro is undoable.
// Legacy DSL scripts (SET / CLEAR / FOR ... TO / LOG) are dispatched to CompileMacro;
// all other scripts are executed in the sandboxed Starlark runtime.
func RunMacro(wb *workbook.Workbook, hist *command.History, sheetID, source string) (ScriptOutput, error) {
	if !isLegacyMacroDSL(source) {
		return RunStarlarkMacro(wb, hist, sheetID, source)
	}
	batch, logs, err := CompileMacro(sheetID, source)
	if err != nil {
		return ScriptOutput{}, err
	}
	if len(batch.Commands) > 0 {
		if hist != nil {
			if _, err := hist.Execute(wb, batch); err != nil {
				return ScriptOutput{}, err
			}
		} else {
			if _, err := batch.Do(wb); err != nil {
				return ScriptOutput{}, err
			}
		}
	}
	return ScriptOutput{CommandsApplied: len(batch.Commands), Logs: logs}, nil
}

// isLegacyMacroDSL reports whether the first non-empty, non-comment line uses
// the legacy line-oriented macro DSL (SET / CLEAR / FOR ... TO / LOG).
func isLegacyMacroDSL(source string) bool {
	for _, raw := range strings.Split(source, "\n") {
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, "//") {
			continue
		}
		upper := strings.ToUpper(line)
		switch {
		case strings.HasPrefix(upper, "SET "):
			rest := strings.TrimSpace(line[4:])
			addr, _, ok := strings.Cut(rest, "=")
			return ok && strings.TrimSpace(addr) != ""
		case strings.HasPrefix(upper, "CLEAR "):
			rest := strings.TrimSpace(line[6:])
			return !strings.HasPrefix(rest, "=") && !strings.HasPrefix(rest, "(")
		case strings.HasPrefix(upper, "LOG "):
			rest := strings.TrimSpace(line[4:])
			return !strings.HasPrefix(rest, "=") && !strings.HasPrefix(rest, "(")
		case strings.HasPrefix(upper, "FOR "):
			_, _, _, err := parseForHeader(line)
			return err == nil
		default:
			return false
		}
	}
	return false
}

func expandVars(s string, vars map[string]int) string {
	out := s
	for k, v := range vars {
		out = strings.ReplaceAll(out, "{"+k+"}", strconv.Itoa(v))
	}
	return out
}

func findMatchingEnd(lines []string, forIdx, limit int) int {
	depth := 1
	for i := forIdx + 1; i < limit; i++ {
		u := strings.ToUpper(strings.TrimSpace(lines[i]))
		if strings.HasPrefix(u, "FOR ") {
			depth++
		} else if u == "END" {
			depth--
			if depth == 0 {
				return i
			}
		}
	}
	return -1
}

func parseForHeader(line string) (string, int, int, error) {
	rest := strings.TrimSpace(line[4:])
	varPart, rangePart, ok := strings.Cut(rest, "=")
	if !ok {
		return "", 0, 0, fmt.Errorf("invalid FOR syntax")
	}
	upperRange := strings.ToUpper(rangePart)
	toIdx := strings.Index(upperRange, " TO ")
	if toIdx < 0 {
		return "", 0, 0, fmt.Errorf("expected TO in FOR header")
	}
	from, err1 := strconv.Atoi(strings.TrimSpace(rangePart[:toIdx]))
	to, err2 := strconv.Atoi(strings.TrimSpace(rangePart[toIdx+4:]))
	if err1 != nil || err2 != nil {
		return "", 0, 0, fmt.Errorf("invalid integer bounds in FOR header")
	}
	return strings.TrimSpace(varPart), from, to, nil
}
