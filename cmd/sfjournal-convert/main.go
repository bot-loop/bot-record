// sfjournal-convert는 software-factory 저널을 record.Run으로 바꾸고 전부 검사를 통과하는지 확인한다.
package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/bot-loop/bot-record/record"
	"github.com/bot-loop/bot-record/sfjournal"
)

func main() {
	os.Exit(run(context.Background(), os.Args[1:], os.Stdout, os.Stderr))
}

// run은 종료 코드를 돌려준다. 0: 검사 실패 없음, 1: 검사 실패 있음, 2: 옵션·저널 열기·모르는 outcome.
func run(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("sfjournal-convert", flag.ContinueOnError)
	fs.SetOutput(stderr)
	journal := fs.String("journal", "", "software-factory journal.db 경로")
	repository := fs.String("repository", "", "owner/name")
	trigger := fs.String("trigger", "", "human|schedule|interject|bot")
	out := fs.String("out", "", "바꾼 record.Run을 JSONL로 쓸 경로")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if *journal == "" {
		say(stderr, "-journal이 필요함\n")
		return 2
	}
	db, err := sfjournal.Open(*journal)
	if err != nil {
		say(stderr, "%v\n읽기 전용으로 못 열면 저널을 복사해서 다시 시도\n", err)
		return 2
	}
	defer func() { _ = db.Close() }()
	runs, err := sfjournal.ReadRuns(ctx, db)
	if err != nil {
		say(stderr, "%v\n", err)
		return 2
	}
	steps, err := sfjournal.ReadSteps(ctx, db)
	if err != nil {
		say(stderr, "%v\n", err)
		return 2
	}
	converted, sum, err := sfjournal.Convert(runs, steps, sfjournal.Options{Repository: *repository, Trigger: *trigger})
	if err != nil {
		say(stderr, "%v\n", err)
		return 2
	}
	if *out != "" {
		if err := writeJSONL(*out, converted); err != nil {
			say(stderr, "%v\n", err)
			return 2
		}
	}
	say(stdout, "runs=%d converted=%d skipped_open=%d missing_version=%d unknown_provider=%d invalid=%d\n",
		sum.Runs, sum.Converted, sum.SkippedOpen, sum.MissingVersion, sum.UnknownProvider, len(sum.Invalid))
	for _, s := range sum.Invalid {
		say(stdout, "invalid %s\n", s)
	}
	if len(sum.Invalid) > 0 {
		return 1
	}
	return 0
}

// say는 표준 출력·오류 쓰기다. 터미널에 쓰는 실패는 달리 알릴 곳이 없어 버린다.
func say(w io.Writer, format string, a ...any) {
	_, _ = fmt.Fprintf(w, format, a...)
}

func writeJSONL(path string, runs []record.Run) (err error) {
	f, err := os.Create(path)
	if err != nil {
		return fmt.Errorf("-out 파일 만들기 실패: %w", err)
	}
	defer func() { err = errors.Join(err, f.Close()) }()
	w := bufio.NewWriter(f)
	enc := json.NewEncoder(w)
	for _, r := range runs {
		if err := enc.Encode(r); err != nil {
			return fmt.Errorf("-out 쓰기 실패: %w", err)
		}
	}
	return w.Flush()
}
