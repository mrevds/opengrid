package bench

import (
	"math"
	"path/filepath"
	"runtime"
	"runtime/metrics"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"opengrid/internal/core/coord"
	"opengrid/internal/core/formula/dag"
	"opengrid/internal/core/io/xlsxio"
	"opengrid/internal/core/value"
	"opengrid/internal/core/workbook"
)

func TestGeneratorRoundtrip(t *testing.T) {
	spec := Spec{
		Sheets:           2,
		Rows:             50,
		ValueCols:        4,
		FormulaCols:      3,
		SharedStringPool: 20,
		WithStyles:       true,
	}
	path := filepath.Join(t.TempDir(), "tiny.xlsx")
	sz, err := GenerateXLSX(path, spec)
	if err != nil {
		t.Fatalf("GenerateXLSX: %v", err)
	}
	if sz <= 0 {
		t.Fatalf("expected positive file size, got %d", sz)
	}

	wb, err := xlsxio.ReadFile(path)
	if err != nil {
		t.Fatalf("xlsxio.ReadFile: %v", err)
	}
	if len(wb.Sheets) != 2 {
		t.Fatalf("sheets = %d, want 2", len(wb.Sheets))
	}

	eng := dag.NewEngine(nil)
	eng.RecalcAll(wb)

	sh := wb.Sheets[0]
	a2 := sh.Grid.GetValue(coord.CellRef{Row: 1, Col: 0}).Num
	b2 := sh.Grid.GetValue(coord.CellRef{Row: 1, Col: 1}).Num
	e2 := sh.Grid.GetValue(coord.CellRef{Row: 1, Col: 4})
	f2 := sh.Grid.GetValue(coord.CellRef{Row: 1, Col: 5})
	g2 := sh.Grid.GetValue(coord.CellRef{Row: 1, Col: 6})

	if e2.Kind != value.KindNumber || math.Abs(e2.Num-(a2+b2*1.05)) > 1e-4 {
		t.Fatalf("E2 = %v, want %v", e2, a2+b2*1.05)
	}
	if f2.Kind != value.KindNumber || math.Abs(f2.Num-(a2+b2)) > 1e-4 {
		t.Fatalf("F2 = %v, want %v", f2, a2+b2)
	}
	if g2.Kind != value.KindNumber || math.Abs(g2.Num-(a2-b2*0.25)) > 1e-4 {
		t.Fatalf("G2 = %v, want %v", g2, a2-b2*0.25)
	}
}

func benchmarkOpenSpec(b *testing.B, spec Spec) {
	b.Helper()
	path := filepath.Join(b.TempDir(), "bench.xlsx")
	sz, err := GenerateXLSX(path, spec)
	if err != nil {
		b.Fatalf("GenerateXLSX: %v", err)
	}
	sizeMB := float64(sz) / (1024 * 1024)
	b.Logf("generated fixture %.2f MB", sizeMB)

	runtime.GC()
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)

	sampleHeapInuse := func() uint64 {
		samples := [2]metrics.Sample{
			{Name: "/memory/classes/heap/objects:bytes"},
			{Name: "/memory/classes/heap/unused:bytes"},
		}
		metrics.Read(samples[:])
		var total uint64
		for i := range samples {
			if samples[i].Value.Kind() == metrics.KindUint64 {
				total += samples[i].Value.Uint64()
			}
		}
		return total
	}

	var peakHeap atomic.Uint64
	peakHeap.Store(max(before.HeapInuse, sampleHeapInuse()))

	stopSampler := make(chan struct{})
	var samplerWG sync.WaitGroup
	samplerWG.Add(1)
	go func() {
		defer samplerWG.Done()
		ticker := time.NewTicker(5 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-stopSampler:
				return
			case <-ticker.C:
				cur := sampleHeapInuse()
				for {
					prev := peakHeap.Load()
					if cur <= prev || peakHeap.CompareAndSwap(prev, cur) {
						break
					}
				}
			}
		}
	}()

	var lastWB *workbook.Workbook
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		wb, err := xlsxio.ReadFileWithProgress(path, "", nil)
		if err != nil {
			close(stopSampler)
			samplerWG.Wait()
			b.Fatalf("ReadFileWithProgress: %v", err)
		}
		eng := dag.NewEngine(nil)
		wb.Recalc = eng
		eng.RecalcOnOpen(wb)
		lastWB = wb
	}
	b.StopTimer()

	close(stopSampler)
	samplerWG.Wait()

	runtime.ReadMemStats(&after)
	runtime.KeepAlive(lastWB)

	peakObserved := max(peakHeap.Load(), after.HeapInuse)
	secs := b.Elapsed().Seconds() / float64(b.N)
	if secs > 0 {
		b.ReportMetric(sizeMB/secs, "MB/s")
	}
	allocBytes := after.TotalAlloc - before.TotalAlloc
	b.ReportMetric(float64(allocBytes)/(1024*1024)/float64(b.N), "alloc-MB/op")
	b.ReportMetric(float64(after.HeapInuse)/(1024*1024), "heap-inuse-MB")
	b.ReportMetric(float64(peakObserved)/(1024*1024), "peak-heap-MB")
}

func BenchmarkOpenCI(b *testing.B) {
	benchmarkOpenSpec(b, SpecCI())
}

func BenchmarkOpen50MB(b *testing.B) {
	if testing.Short() {
		b.Skip("skipping 50 MB benchmark in -short mode")
	}
	benchmarkOpenSpec(b, Spec50MB())
}

func BenchmarkOpen100MB(b *testing.B) {
	if testing.Short() {
		b.Skip("skipping 100 MB benchmark in -short mode")
	}
	benchmarkOpenSpec(b, Spec100MB())
}

func benchmarkRecalcSpec(b *testing.B, spec Spec) {
	b.Helper()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		b.StopTimer()
		wb := GenerateWorkbook(spec)
		eng := dag.NewEngine(nil)
		runtime.GC()
		var mBefore, mAfter runtime.MemStats
		runtime.ReadMemStats(&mBefore)
		b.StartTimer()
		eng.RecalcAll(wb)
		b.StopTimer()
		runtime.ReadMemStats(&mAfter)
		if mAfter.HeapInuse > 0 {
			b.ReportMetric(float64(mAfter.HeapInuse)/(1024*1024), "heap-inuse-MB")
		}
		_ = mBefore
	}
}

func BenchmarkRecalcCI(b *testing.B) {
	benchmarkRecalcSpec(b, SpecCI())
}

func BenchmarkRecalc1MFormulas(b *testing.B) {
	if testing.Short() {
		b.Skip("skipping 1M-formula benchmark in -short mode")
	}
	benchmarkRecalcSpec(b, Spec1MFormulas())
}

func benchmarkSaveSpec(b *testing.B, spec Spec) {
	b.Helper()
	wb := GenerateWorkbook(spec)
	eng := dag.NewEngine(nil)
	eng.RecalcAll(wb)
	dir := b.TempDir()

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		out := filepath.Join(dir, "out.xlsx")
		if err := xlsxio.WriteFileAtomic(out, wb); err != nil {
			b.Fatalf("WriteFileAtomic: %v", err)
		}
	}
}

func BenchmarkSaveCI(b *testing.B) {
	benchmarkSaveSpec(b, SpecSaveCI())
}

func BenchmarkSaveLarge(b *testing.B) {
	if testing.Short() {
		b.Skip("skipping large save benchmark in -short mode")
	}
	benchmarkSaveSpec(b, SpecSaveLarge())
}
