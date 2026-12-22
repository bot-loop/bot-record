package baseline

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRESTPRActivity(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer tok" {
			http.Error(w, "no", http.StatusUnauthorized)
			return
		}
		switch r.URL.Path {
		case "/repos/o/r/pulls/7/reviews":
			_, _ = fmt.Fprint(w, `[{"user":{"login":"github-actions[bot]"},"state":"COMMENTED"},{"user":{"login":"alice"},"state":"APPROVED"},{"user":{"login":"bob"},"state":"PENDING"}]`)
		case "/repos/o/r/pulls/7/commits":
			// 팩토리 커밋은 로그인이 없고 이름만 있다.
			_, _ = fmt.Fprint(w, `[{"author":null,"commit":{"author":{"name":"factory-id"}}},{"author":{"login":""},"commit":{"author":{"name":"factory-id"}}},{"author":{"login":"alice"},"commit":{"author":{"name":"factory-id"}}}]`)
		case "/repos/o/r/issues/7/comments":
			_, _ = fmt.Fprint(w, `[{"user":{"login":"alice"},"body":"/rework 테스트 보강"},{"user":{"login":"alice"},"body":"좋아요"},{"user":{"login":"github-actions[bot]"},"body":"/rework 안내"}]`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	got, err := REST{BaseURL: srv.URL, Token: "tok"}.PRActivity(context.Background(), "o/r", 7, []string{"github-actions[bot]", "factory-id"})
	if err != nil {
		t.Fatal(err)
	}
	// 리뷰: 봇 1·PENDING 1 제외, 사람 1. 커밋: 이름이 factory-id인 둘 제외, 로그인이 alice인 1.
	if want := (PRActivity{HumanReviews: 1, HumanCommits: 1, ReworkComments: 1}); got != want {
		t.Fatalf("%+v여야 함: %+v", want, got)
	}
}

func TestRESTPaginates(t *testing.T) {
	var pages int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasSuffix(r.URL.Path, "/reviews") {
			_, _ = fmt.Fprint(w, `[]`)
			return
		}
		pages++
		n := 100
		if r.URL.Query().Get("page") == "2" {
			n = 5
		}
		items := make([]string, n)
		for i := range items {
			items[i] = `{"user":{"login":"alice"},"state":"COMMENTED"}`
		}
		_, _ = fmt.Fprintf(w, "[%s]", strings.Join(items, ","))
	}))
	defer srv.Close()
	got, err := REST{BaseURL: srv.URL}.PRActivity(context.Background(), "o/r", 1, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got.HumanReviews != 105 || pages != 2 {
		t.Fatalf("2쪽에 걸쳐 105건이어야 함: %+v, 요청 %d", got, pages)
	}
}

func TestRESTHTTPError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "x", http.StatusForbidden)
	}))
	defer srv.Close()
	if _, err := (REST{BaseURL: srv.URL}).PRActivity(context.Background(), "o/r", 1, nil); err == nil || !strings.Contains(err.Error(), "403") {
		t.Fatalf("403 오류가 필요함: %v", err)
	}
}

type fakeGH map[int]error

func (f fakeGH) PRActivity(_ context.Context, _ string, pr int, _ []string) (PRActivity, error) {
	if err := f[pr]; err != nil {
		return PRActivity{}, err
	}
	return PRActivity{HumanReviews: 1, HumanCommits: 2, ReworkComments: 3}, nil
}

func TestSummarize(t *testing.T) {
	tickets := []Ticket{
		{TaskID: "a", Repo: "o/r", PR: 1, Reruns: 2},
		{TaskID: "b", Repo: "o/r", PR: 2, Reruns: 5},
		{TaskID: "c", Repo: "o/r"},
	}
	got := Summarize(context.Background(), fakeGH{2: errors.New("boom")}, tickets, nil)
	if got.Tickets != 1 || got.Failed != 2 || len(got.FailedTasks) != 2 {
		t.Fatalf("실패 2(오류 1, PR 없음 1), 일감 1이어야 함: %+v", got)
	}
	if got.Reruns != 2 || got.Total() != 2+1+2+3 {
		t.Fatalf("실패한 일감은 재실행 수도 합계에서 빠져야 함: %+v", got)
	}
	if s := got.String(); s != "합 8 / 일감 1 (일감당 8.00), 조회 실패 2" {
		t.Fatalf("출력이 어긋남: %q", s)
	}
}

func TestSummarizeEmpty(t *testing.T) {
	if s := Summarize(context.Background(), fakeGH{}, nil, nil).String(); !strings.Contains(s, "표본 없음") {
		t.Fatalf("0으로 나누지 말고 표본 없음이어야 함: %q", s)
	}
}
