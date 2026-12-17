package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"

	"opengrid/pkg/opengrid"
)

func main() {
	wb := opengrid.New()
	sh := wb.ActiveSheet()
	nums := []string{"3", "1", "4", "1", "5", "9", "2", "6", "5", "3"}
	txt := []string{"apple", "Banana", "cherry", "date", "Elder", "fig", "grape", "apple", "kiwi", "lemon"}
	ks := []string{"2.5", "3.1", "4.9", "5.2", "6.8", "7.1", "8.4", "9.9", "10.2", "11.6"}
	for i := 0; i < 10; i++ {
		r := i + 1
		_ = sh.Set(fmt.Sprintf("H%d", r), nums[i])
		_ = sh.Set(fmt.Sprintf("I%d", r), txt[i])
		_ = sh.Set(fmt.Sprintf("J%d", r), fmt.Sprintf("%d", 45000+i*37))
		_ = sh.Set(fmt.Sprintf("K%d", r), ks[i])
		_ = sh.Set(fmt.Sprintf("L%d", r), "TRUE")
	}
	f, err := os.Open(os.Args[1])
	if err != nil {
		panic(err)
	}
	defer func() { _ = f.Close() }()
	sc := bufio.NewScanner(f)
	rows := map[int]string{}
	row := 1
	for sc.Scan() {
		line := sc.Text()
		if line == "" {
			continue
		}
		if err := sh.Set(fmt.Sprintf("A%d", row), line); err != nil {
			fmt.Fprintln(os.Stderr, "set", row, line, err)
		}
		rows[row] = line
		row += 8
	}
	wb.Recalc()
	out := map[string][2]string{}
	for r, line := range rows {
		v, _ := sh.Get(fmt.Sprintf("A%d", r))
		out[fmt.Sprint(r)] = [2]string{line, v}
	}
	b, _ := json.MarshalIndent(out, "", " ")
	if err := os.WriteFile(os.Args[3], b, 0o644); err != nil {
		panic(err)
	}
	if err := wb.SaveXLSX(os.Args[2]); err != nil {
		panic(err)
	}
}
