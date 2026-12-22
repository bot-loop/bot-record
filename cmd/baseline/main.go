// baseline은 software-factory 저널(복사본)과 GitHub에서 기준선 지표를 재서 표로 낸다.
package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/bot-loop/bot-record/baseline"
	"github.com/bot-loop/bot-record/sfjournal"
)

func main() {
	os.Exit(run(context.Background(), os.Args[1:], os.Stdout, os.Stderr, os.Getenv("GH_TOKEN"), ""))
}

type journalFlags []string

func (j *journalFlags) String() string { return strings.Join(*j, ",") }
func (j *journalFlags) Set(v string) error {
	*j = append(*j, v)
	return nil
}

// run은 종료 코드를 돌려준다. 0: 측정함, 2: 옵션·저널 열기·토큰 오류. apiBase는 테스트용이다.
func run(ctx context.Context, args []string, stdout, stderr io.Writer, token, apiBase string) int {
	fs := flag.NewFlagSet("baseline", flag.ContinueOnError)
	fs.SetOutput(stderr)
	var journals journalFlags
	fs.Var(&journals, "journal", "이름=journal.db 경로(복사본). 여러 번 쓸 수 있음")
	botsFlag := fs.String("bots", "", "사람으로 세지 않을 작성자를 쉼표로(github-actions[bot]은 항상 포함)")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if len(journals) == 0 {
		say(stderr, "-journal 이름=경로가 필요함\n")
		return 2
	}
	if token == "" {
		say(stderr, "GH_TOKEN 환경 변수가 필요함\n")
		return 2
	}
	bots := append([]string{}, baseline.DefaultBots...)
	for _, b := range strings.Split(*botsFlag, ",") {
		if b = strings.TrimSpace(b); b != "" {
			bots = append(bots, b)
		}
	}
	gh := baseline.REST{BaseURL: apiBase, Token: token}

	var exhausted, unchanged baseline.Ratio
	var total baseline.Interventions
	say(stdout, "| 저장소 | 실행 | 기간(UTC) | 재시도 소진율 | 무수정 머지율 | 사람 개입 |\n|---|---|---|---|---|---|\n")
	for _, spec := range journals {
		name, path, ok := strings.Cut(spec, "=")
		if !ok || name == "" || path == "" {
			say(stderr, "-journal은 이름=경로 형식: %q\n", spec)
			return 2
		}
		m, err := measure(ctx, path)
		if err != nil {
			say(stderr, "%s: %v\n읽기 전용으로 못 열면 저널을 복사해서 다시 시도\n", name, err)
			return 2
		}
		iv := baseline.Summarize(ctx, gh, m.Tickets, bots)
		period := "-"
		if m.Runs > 0 {
			period = m.From.Format("2006-01-02") + " ~ " + m.To.Format("2006-01-02")
		}
		say(stdout, "| %s | %d | %s | %s | %s | %s |\n", name, m.Runs, period, m.RetryExhausted, m.MergedUnchanged, iv)
		for _, t := range iv.FailedTasks {
			say(stdout, "조회 실패: %s 일감 %s\n", name, t)
		}
		exhausted = exhausted.Add(m.RetryExhausted)
		unchanged = unchanged.Add(m.MergedUnchanged)
		total.Tickets += iv.Tickets
		total.Failed += iv.Failed
		total.Reruns += iv.Reruns
		total.Reviews += iv.Reviews
		total.Commits += iv.Commits
		total.Reworks += iv.Reworks
	}
	say(stdout, "\n합계\n- 재시도 소진율: %s\n- 무수정 머지율: %s\n- 티켓당 사람 개입: %s\n", exhausted, unchanged, total)
	say(stdout, "  재실행 %d, 사람 리뷰 %d, 사람 커밋 %d, /rework 댓글 %d\n", total.Reruns, total.Reviews, total.Commits, total.Reworks)
	say(stdout, "- 위키 미답변률: 측정 불가(질문 기록 없음)\n")
	return 0
}

func measure(ctx context.Context, path string) (baseline.JournalMetrics, error) {
	db, err := sfjournal.Open(path)
	if err != nil {
		return baseline.JournalMetrics{}, err
	}
	defer func() { _ = db.Close() }()
	runs, err := sfjournal.ReadRuns(ctx, db)
	if err != nil {
		return baseline.JournalMetrics{}, err
	}
	return baseline.FromJournal(runs), nil
}

// say는 표준 출력·오류 쓰기다. 터미널에 쓰는 실패는 달리 알릴 곳이 없어 버린다.
func say(w io.Writer, format string, a ...any) {
	_, _ = fmt.Fprintf(w, format, a...)
}
