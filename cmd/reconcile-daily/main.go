// reconcile-daily는 하루 단위 대사를 돌린다. 봇 호출 기록과 trace 수를 맞춰 보고,
// 문제나 수집 오류가 있으면 종료 코드 1, 인자나 기대 목록이 틀리면 2를 돌려준다.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/bot-loop/bot-record/reconcile"
)

func main() {
	os.Exit(run(context.Background(), os.Args[1:], time.Now, os.Stdout, os.Stderr))
}

func run(ctx context.Context, args []string, now func() time.Time, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("reconcile-daily", flag.ContinueOnError)
	fs.SetOutput(stderr)
	expectPath := fs.String("expect", "", "기대 봇 목록 JSON 파일")
	callsDir := fs.String("calls-dir", "", "호출 기록 폴더")
	tracesFile := fs.String("traces-file", "", "trace 수 JSON 파일")
	dayArg := fs.String("day", "", "대사할 UTC 날짜 YYYY-MM-DD(기본: 어제)")
	asJSON := fs.Bool("json", false, "JSON으로 출력")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if *expectPath == "" || *callsDir == "" || *tracesFile == "" {
		return usageError(stderr, "-expect, -calls-dir, -traces-file이 필요함")
	}
	if *dayArg == "" {
		*dayArg = now().UTC().AddDate(0, 0, -1).Format(time.DateOnly)
	}
	day, err := reconcile.ParseDay(*dayArg)
	if err != nil {
		return usageError(stderr, err)
	}
	expect, err := readExpect(*expectPath)
	if err != nil {
		return usageError(stderr, err)
	}

	report, errs := reconcile.Collect(ctx, day, expect, reconcile.CallLog{Dir: *callsDir}, reconcile.FileTraces{Path: *tracesFile})
	if *asJSON {
		err = writeJSON(stdout, report, errs)
	} else {
		err = writeText(stdout, report, errs)
	}
	if err != nil {
		return usageError(stderr, err)
	}
	if !report.OK() || len(errs) > 0 {
		return 1
	}
	return 0
}

// usageError는 stderr에 원인을 적고 인자·입력 오류 종료 코드를 돌려준다. 진단 출력이 막혀도 할 수 있는 일이 없어 쓰기 오류는 버린다.
func usageError(stderr io.Writer, msg any) int {
	_, _ = fmt.Fprintln(stderr, msg)
	return 2
}

func readExpect(path string) ([]reconcile.Expectation, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("기대 목록 읽기: %w", err)
	}
	var expect []reconcile.Expectation
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&expect); err != nil {
		return nil, fmt.Errorf("기대 목록 %s: %w", path, err)
	}
	return expect, nil
}

func writeText(w io.Writer, r reconcile.Report, errs []error) error {
	if _, err := fmt.Fprintf(w, "day=%s ok=%t problems=%d\n", r.Day, r.OK() && len(errs) == 0, len(r.Problems)); err != nil {
		return err
	}
	for _, p := range r.Problems {
		if _, err := fmt.Fprintf(w, "%s bot=%s calls=%d traces=%d %s\n", p.Kind, p.Bot, p.Calls, p.Traces, p.Detail); err != nil {
			return err
		}
	}
	for _, e := range errs {
		if _, err := fmt.Fprintf(w, "error %s\n", e); err != nil {
			return err
		}
	}
	return nil
}

func writeJSON(w io.Writer, r reconcile.Report, errs []error) error {
	out := struct {
		Day      string              `json:"day"`
		OK       bool                `json:"ok"`
		Problems []reconcile.Problem `json:"problems"`
		Errors   []string            `json:"errors"`
	}{
		Day:      r.Day,
		OK:       r.OK() && len(errs) == 0,
		Problems: append([]reconcile.Problem{}, r.Problems...),
		Errors:   make([]string, 0, len(errs)),
	}
	for _, e := range errs {
		out.Errors = append(out.Errors, e.Error())
	}
	return json.NewEncoder(w).Encode(out)
}
