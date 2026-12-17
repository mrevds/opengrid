package funcs

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"opengrid/internal/core/value"
)

const (
	pyExecTimeout    = 3 * time.Second
	pyMaxStdoutBytes = 16 << 20 // 16 MiB cap on serialized Python stdout
	pyMaxMatrixCells = 2_000_000
	pyCommonScript   = `import sys, json, math, statistics

try:
    import resource
    _mem_limit = 256 * 1024 * 1024
    for _rname in ("RLIMIT_AS", "RLIMIT_DATA"):
        _res = getattr(resource, _rname, None)
        if _res is not None:
            try:
                resource.setrlimit(_res, (_mem_limit, _mem_limit))
                break
            except (ValueError, OSError):
                pass
except ImportError:
    pass

def _normalize(v):
    if isinstance(v, tuple):
        return [_normalize(x) for x in v]
    if isinstance(v, list):
        return [_normalize(x) for x in v]
    return v

def _run_payload(payload):
    code = payload["code"]
    args = payload.get("args", [])
    ns = {
        "args": args,
        "xl": lambda i: args[i] if isinstance(i, int) and not isinstance(i, bool) and 0 <= i < len(args) else None,
        "math": math,
        "statistics": statistics,
        "json": json,
        "result": None,
    }
    try:
        val = eval(compile(code, "<PY>", "eval"), ns)
    except SyntaxError:
        exec(compile(code, "<PY>", "exec"), ns)
        val = ns.get("result")
    return {"ok": True, "val": _normalize(val)}

_out = sys.stdout
sys.stdout = sys.stderr
`
	pyWrapperScript = pyCommonScript + `try:
    _resp = _run_payload(json.loads(sys.stdin.read()))
    _out.write(json.dumps(_resp, allow_nan=False))
except Exception as e:
    _out.write(json.dumps({"ok": False, "err": str(e)}))
`
	pyBatchWrapperScript = pyCommonScript + `while True:
    _line = sys.stdin.readline()
    if not _line:
        break
    _line = _line.strip()
    if not _line:
        continue
    try:
        _resp = _run_payload(json.loads(_line))
        _out.write(json.dumps(_resp, allow_nan=False) + "\n")
    except Exception as e:
        _out.write(json.dumps({"ok": False, "err": str(e)}) + "\n")
    _out.flush()
`
)

var (
	allowLocalPython     atomic.Bool
	pythonBlockedForFile atomic.Bool
	lastPyError          atomic.Value // stores string
	pyBatchSpawnCount    atomic.Int64
	errPyWorkerDead      = errors.New("python batch worker unavailable")
)

// SetAllowLocalPython enables or disables execution of the local PY() formula function.
// Local Python execution is disabled by default.
func SetAllowLocalPython(enabled bool) {
	allowLocalPython.Store(enabled)
}

// AllowLocalPython reports whether local PY() formula execution is enabled.
func AllowLocalPython() bool {
	return allowLocalPython.Load()
}

// SetPythonBlockedForFile records whether PY() is blocked because the current file has not been approved.
func SetPythonBlockedForFile(blocked bool) {
	pythonBlockedForFile.Store(blocked)
}

// PythonBlockedForFile reports whether PY() is blocked pending file approval.
func PythonBlockedForFile() bool {
	return pythonBlockedForFile.Load()
}

// PythonBlockReason returns a human-readable explanation of why PY() is blocked or failed.
func PythonBlockReason() string {
	if PythonBlockedForFile() {
		return "Python is blocked for this file until you approve it"
	}
	if !AllowLocalPython() {
		return "Python is disabled in Options -> Formulas -> Allow local PY()"
	}
	if _, err := exec.LookPath("python3"); err != nil {
		return "python3 not found in PATH"
	}
	if msg := getLastPyError(); msg != "" {
		return msg
	}
	return "Calculated result error"
}

// PythonBatchSpawnCount returns the cumulative number of persistent Python batch workers spawned.
func PythonBatchSpawnCount() int64 {
	return pyBatchSpawnCount.Load()
}

func setLastPyError(msg string) {
	lastPyError.Store(msg)
}

func getLastPyError() string {
	if v := lastPyError.Load(); v != nil {
		return v.(string)
	}
	return ""
}

type pyReadMsg struct {
	line []byte
	err  error
}

type pyWorker struct {
	cmd      *exec.Cmd
	stdin    io.WriteCloser
	stdout   io.ReadCloser
	readCh   chan pyReadMsg
	callMu   sync.Mutex
	dead     bool
	waitOnce sync.Once
}

type pyBatchManager struct {
	mu     sync.Mutex
	depth  int
	worker *pyWorker
}

var pyBatch = &pyBatchManager{}

// BeginPythonBatch starts a reference-counted recalculation batch that lazily shares
// a single persistent python3 worker process across all PY() invocations until end() is called.
func BeginPythonBatch() (end func()) {
	pyBatch.mu.Lock()
	pyBatch.depth++
	pyBatch.mu.Unlock()

	var once sync.Once
	return func() {
		once.Do(func() {
			pyBatch.end()
		})
	}
}

func (m *pyBatchManager) end() {
	m.mu.Lock()
	if m.depth > 0 {
		m.depth--
	}
	var w *pyWorker
	if m.depth == 0 && m.worker != nil {
		w = m.worker
		m.worker = nil
	}
	m.mu.Unlock()

	if w != nil {
		w.close()
	}
}

func (m *pyBatchManager) getWorker() (w *pyWorker, inBatch bool, err error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.depth == 0 {
		return nil, false, nil
	}
	if m.worker == nil {
		w, err = startPyWorker()
		if err != nil {
			return nil, true, err
		}
		m.worker = w
		pyBatchSpawnCount.Add(1)
	}
	return m.worker, true, nil
}

func (m *pyBatchManager) resetWorker(w *pyWorker) {
	m.mu.Lock()
	if m.worker == w {
		m.worker = nil
	}
	m.mu.Unlock()
}

func startPyWorker() (*pyWorker, error) {
	cmd := exec.Command("python3", "-I", "-S", "-u", "-c", pyBatchWrapperScript)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		_ = stdin.Close()
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		_ = stdin.Close()
		_ = stdout.Close()
		return nil, err
	}

	w := &pyWorker{
		cmd:    cmd,
		stdin:  stdin,
		stdout: stdout,
		readCh: make(chan pyReadMsg, 1),
	}
	go func() {
		defer close(w.readCh)
		reader := bufio.NewReaderSize(w.stdout, 64*1024)
		for {
			line, err := readBoundedLine(reader, pyMaxStdoutBytes)
			trimmed := bytes.TrimSpace(line)
			if len(trimmed) > 0 {
				w.readCh <- pyReadMsg{line: trimmed, err: err}
				if err != nil {
					return
				}
				continue
			}
			if err != nil {
				w.readCh <- pyReadMsg{err: err}
				return
			}
		}
	}()
	return w, nil
}

func readBoundedLine(r *bufio.Reader, max int) ([]byte, error) {
	var buf []byte
	for {
		frag, err := r.ReadSlice('\n')
		if len(buf)+len(frag) > max {
			return nil, bytes.ErrTooLarge
		}
		buf = append(buf, frag...)
		if !errors.Is(err, bufio.ErrBufferFull) {
			return buf, err
		}
	}
}

func (w *pyWorker) eval(payload []byte, timeout time.Duration) ([]byte, error) {
	w.callMu.Lock()
	defer w.callMu.Unlock()
	if w.dead {
		return nil, errPyWorkerDead
	}

	line := make([]byte, len(payload)+1)
	copy(line, payload)
	line[len(payload)] = '\n'
	if _, err := w.stdin.Write(line); err != nil {
		w.shutdownLocked(true)
		return nil, errPyWorkerDead
	}

	timer := time.NewTimer(timeout)
	defer timer.Stop()

	select {
	case msg, ok := <-w.readCh:
		if !ok {
			w.shutdownLocked(true)
			return nil, fmt.Errorf("python worker exited unexpectedly")
		}
		if msg.err != nil {
			w.shutdownLocked(true)
			if len(msg.line) > 0 {
				return msg.line, nil
			}
			return nil, msg.err
		}
		return msg.line, nil
	case <-timer.C:
		w.shutdownLocked(true)
		return nil, context.DeadlineExceeded
	}
}

func (w *pyWorker) close() {
	w.callMu.Lock()
	defer w.callMu.Unlock()
	w.shutdownLocked(false)
}

func (w *pyWorker) shutdownLocked(forceKill bool) {
	if w.dead {
		return
	}
	w.dead = true
	_ = w.stdin.Close()
	if forceKill && w.cmd.Process != nil {
		_ = w.cmd.Process.Kill()
	}
	if !forceKill {
		t := time.NewTimer(500 * time.Millisecond)
		select {
		case _, ok := <-w.readCh:
			t.Stop()
			if ok {
				for range w.readCh {
				}
			}
		case <-t.C:
			if w.cmd.Process != nil {
				_ = w.cmd.Process.Kill()
			}
			for range w.readCh {
			}
		}
	} else {
		for range w.readCh {
		}
	}
	w.waitOnce.Do(func() {
		_ = w.cmd.Wait()
	})
}

func registerPython(r *Registry) {
	r.RegisterArray("PY", fnPy)
}

type pyRequest struct {
	Code string `json:"code"`
	Args []any  `json:"args"`
}

type pyResponse struct {
	Ok  bool   `json:"ok"`
	Val any    `json:"val"`
	Err string `json:"err"`
}

type limitedBuffer struct {
	buf bytes.Buffer
	max int
}

func (l *limitedBuffer) Write(p []byte) (int, error) {
	if l.buf.Len()+len(p) > l.max {
		return 0, bytes.ErrTooLarge
	}
	return l.buf.Write(p)
}

func evalPyOneShot(payload []byte) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), pyExecTimeout)
	defer cancel()

	cmd := exec.CommandContext(ctx, "python3", "-I", "-S", "-c", pyWrapperScript)
	cmd.WaitDelay = 500 * time.Millisecond
	cmd.Stdin = bytes.NewReader(payload)
	stdout := &limitedBuffer{max: pyMaxStdoutBytes}
	cmd.Stdout = stdout

	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, err
	}
	return stdout.buf.Bytes(), nil
}

func evalPyPayload(payload []byte) ([]byte, error) {
	for attempt := 0; attempt < 2; attempt++ {
		w, inBatch, err := pyBatch.getWorker()
		if err != nil {
			return nil, err
		}
		if !inBatch {
			return evalPyOneShot(payload)
		}
		out, err := w.eval(payload, pyExecTimeout)
		if err == nil {
			return out, nil
		}
		pyBatch.resetWorker(w)
		if errors.Is(err, errPyWorkerDead) {
			continue
		}
		return nil, err
	}
	return nil, errPyWorkerDead
}

func fnPy(_ Context, args []Arg) (Matrix, value.ErrorCode) {
	if pythonBlockedForFile.Load() || !allowLocalPython.Load() {
		return Matrix{}, value.ErrCalc
	}
	if len(args) < 1 || args[0].Omitted {
		setLastPyError("Python execution failed: missing code argument")
		return Matrix{}, value.ErrValue
	}

	codeVal := args[0].AsScalar()
	if codeVal.IsError() {
		setLastPyError("Python execution failed: code argument evaluated to " + codeVal.Err.String())
		return Matrix{}, codeVal.Err
	}
	code, errCode := ToString(codeVal)
	if errCode != value.ErrNone || strings.TrimSpace(code) == "" {
		setLastPyError("Python execution failed: code argument must be a non-empty string")
		return Matrix{}, value.ErrValue
	}

	encodedArgs := make([]any, len(args)-1)
	for i, a := range args[1:] {
		encodedArgs[i] = encodePyArg(a)
	}

	payload, err := json.Marshal(pyRequest{
		Code: code,
		Args: encodedArgs,
	})
	if err != nil {
		setLastPyError("Python execution failed: could not encode arguments")
		return Matrix{}, value.ErrValue
	}

	rawResp, err := evalPyPayload(payload)
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) {
			setLastPyError("Python timed out")
		} else {
			setLastPyError("Python execution failed: " + err.Error())
		}
		return Matrix{}, value.ErrValue
	}

	var resp pyResponse
	if err := json.Unmarshal(rawResp, &resp); err != nil {
		setLastPyError("Python execution failed: invalid response from Python")
		return Matrix{}, value.ErrValue
	}
	if !resp.Ok {
		if resp.Err != "" {
			setLastPyError("Python execution failed: " + resp.Err)
		} else {
			setLastPyError("Python execution failed")
		}
		return Matrix{}, value.ErrValue
	}

	mat, decErr := decodePyResult(resp.Val)
	if decErr != value.ErrNone {
		setLastPyError("Calculated result error: " + decErr.String())
		return Matrix{}, decErr
	}
	setLastPyError("")
	return mat, value.ErrNone
}

func encodePyArg(a Arg) any {
	if a.Omitted {
		return nil
	}
	if a.IsRange {
		if a.Matrix.Rows <= 0 || a.Matrix.Cols <= 0 {
			return [][]any{}
		}
		rows := make([][]any, a.Matrix.Rows)
		for r := 0; r < a.Matrix.Rows; r++ {
			row := make([]any, a.Matrix.Cols)
			for c := 0; c < a.Matrix.Cols; c++ {
				row[c] = encodePyValue(a.Matrix.At(r, c))
			}
			rows[r] = row
		}
		return rows
	}
	return encodePyValue(a.Scalar)
}

func encodePyValue(v value.Value) any {
	switch v.Kind {
	case value.KindEmpty:
		return nil
	case value.KindNumber:
		return v.Num
	case value.KindString:
		return v.Str
	case value.KindBool:
		return v.Bool
	case value.KindError:
		return v.Err.String()
	default:
		return nil
	}
}

func decodePyResult(v any) (Matrix, value.ErrorCode) {
	items, isList := v.([]any)
	if !isList {
		sv := decodePyScalar(v)
		if sv.IsError() {
			return Matrix{}, sv.Err
		}
		return Matrix{Rows: 1, Cols: 1, Data: []value.Value{sv}}, value.ErrNone
	}

	if len(items) == 0 {
		return Matrix{}, value.ErrCalc
	}

	is2D := false
	maxCols := 1
	for _, item := range items {
		if row, ok := item.([]any); ok {
			is2D = true
			if len(row) > maxCols {
				maxCols = len(row)
			}
		}
	}

	rows := len(items)
	if !is2D {
		if rows > pyMaxMatrixCells {
			return Matrix{}, value.ErrNum
		}
		data := make([]value.Value, rows)
		for r, item := range items {
			data[r] = decodePyScalar(item)
		}
		return Matrix{Rows: rows, Cols: 1, Data: data}, value.ErrNone
	}

	if maxCols == 0 || rows*maxCols > pyMaxMatrixCells {
		return Matrix{}, value.ErrNum
	}

	data := make([]value.Value, rows*maxCols)
	for i := range data {
		data[i] = value.Empty()
	}
	for r, item := range items {
		if row, ok := item.([]any); ok {
			for c, cell := range row {
				data[r*maxCols+c] = decodePyScalar(cell)
			}
		} else {
			data[r*maxCols] = decodePyScalar(item)
		}
	}
	return Matrix{Rows: rows, Cols: maxCols, Data: data}, value.ErrNone
}

func decodePyScalar(v any) value.Value {
	switch x := v.(type) {
	case nil:
		return value.Empty()
	case bool:
		return value.Bool(x)
	case float64:
		return value.Number(x)
	case string:
		return value.String(x)
	default:
		b, err := json.Marshal(x)
		if err != nil {
			return value.Error(value.ErrValue)
		}
		return value.String(string(b))
	}
}
