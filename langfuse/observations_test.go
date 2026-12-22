package langfuse

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

var (
	from = time.Date(2026, 12, 22, 0, 0, 0, 0, time.UTC)
	to   = from.AddDate(0, 0, 1)
)

func obs(traceID, name, start string) string {
	return fmt.Sprintf(`{"id":"o-%s","traceId":%q,"traceName":%q,"startTime":%q}`, traceID, traceID, name, start)
}

func page(cursor string, rows ...string) string {
	meta := `{}`
	if cursor != "" {
		meta = fmt.Sprintf(`{"cursor":%q}`, cursor)
	}
	return fmt.Sprintf(`{"data":[%s],"meta":%s}`, strings.Join(rows, ","), meta)
}

// serve는 요청마다 handler를 부르고 받은 요청을 모아 돌려준다.
func serve(t *testing.T, handler func(n int, w http.ResponseWriter, r *http.Request)) (*Client, *[]*http.Request) {
	t.Helper()
	var reqs []*http.Request
	var n atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reqs = append(reqs, r)
		handler(int(n.Add(1)), w, r)
	}))
	t.Cleanup(srv.Close)
	return &Client{BaseURL: srv.URL, PublicKey: "pk", SecretKey: "sk", MaxPages: 3}, &reqs
}

func body(s string) func(int, http.ResponseWriter, *http.Request) {
	return func(_ int, w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(s)) }
}

func TestRootTraceCounts(t *testing.T) {
	tests := []struct {
		name    string
		handler func(n int, w http.ResponseWriter, r *http.Request)
		want    map[string]int
		wantErr string
		wantReq int
	}{
		{
			name: "한 페이지",
			handler: body(page("",
				obs("a", "review", "2026-12-22T01:00:00.000Z"),
				obs("b", "review", "2026-12-22T02:00:00.000Z"),
				obs("c", "status", "2026-12-22T03:00:00.000Z"))),
			want:    map[string]int{"review": 2, "status": 1},
			wantReq: 1,
		},
		{
			name: "재시도 루트는 같은 trace로 셈",
			handler: body(page("",
				obs("a", "review", "2026-12-22T01:00:00.000Z"),
				obs("a", "review", "2026-12-22T01:05:00.000Z"))),
			want:    map[string]int{"review": 1},
			wantReq: 1,
		},
		{
			name: "빈 페이지에 커서가 와도 멈추지 않음",
			handler: func(n int, w http.ResponseWriter, _ *http.Request) {
				switch n {
				case 1:
					_, _ = w.Write([]byte(page("c1")))
				default:
					_, _ = w.Write([]byte(page("", obs("a", "review", "2026-12-22T01:00:00.000Z"))))
				}
			},
			want:    map[string]int{"review": 1},
			wantReq: 2,
		},
		{
			name: "끝 시각 이상은 세지 않음",
			handler: body(page("",
				obs("a", "review", "2026-12-23T00:00:00.000Z"),
				obs("b", "review", "2026-12-22T23:59:59.999Z"))),
			want:    map[string]int{"review": 1},
			wantReq: 1,
		},
		{
			name:    "이름 없는 루트는 빈 키",
			handler: body(page("", obs("a", "", "2026-12-22T01:00:00.000Z"))),
			want:    map[string]int{"": 1},
			wantReq: 1,
		},
		{
			name: "페이지 상한",
			handler: func(n int, w http.ResponseWriter, _ *http.Request) {
				_, _ = w.Write([]byte(page(fmt.Sprintf("c%d", n))))
			},
			wantErr: "페이지 3개를 넘음, 수를 자를 수 없음",
			wantReq: 3,
		},
		{
			name: "429 한 번 뒤 성공",
			handler: func(n int, w http.ResponseWriter, _ *http.Request) {
				if n == 1 {
					w.Header().Set("Retry-After", "0")
					w.WriteHeader(http.StatusTooManyRequests)
					return
				}
				_, _ = w.Write([]byte(page("", obs("a", "review", "2026-12-22T01:00:00.000Z"))))
			},
			want:    map[string]int{"review": 1},
			wantReq: 2,
		},
		{
			name: "429 두 번",
			handler: func(_ int, w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Retry-After", "0")
				w.WriteHeader(http.StatusTooManyRequests)
			},
			wantErr: "429",
			wantReq: 2,
		},
		{
			name:    "500",
			handler: func(_ int, w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusInternalServerError) },
			wantErr: "500",
			wantReq: 1,
		},
		{
			name:    "깨진 본문",
			handler: body(`{"data":`),
			wantErr: "해석 실패",
			wantReq: 1,
		},
		{
			name:    "traceId 없음",
			handler: body(page("", `{"traceName":"review","startTime":"2026-12-22T01:00:00.000Z"}`)),
			wantErr: "traceId",
			wantReq: 1,
		},
		{
			name:    "startTime 깨짐",
			handler: body(page("", obs("a", "review", "어제"))),
			wantErr: "startTime",
			wantReq: 1,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c, reqs := serve(t, tt.handler)
			got, err := c.RootTraceCounts(context.Background(), from, to)
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("err = %v, want %q 포함", err, tt.wantErr)
				}
			} else if err != nil || !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("got %v, %v; want %v", got, err, tt.want)
			}
			if len(*reqs) != tt.wantReq {
				t.Errorf("요청 %d번, want %d", len(*reqs), tt.wantReq)
			}
		})
	}
}

func TestRequestShape(t *testing.T) {
	c, reqs := serve(t, func(n int, w http.ResponseWriter, _ *http.Request) {
		if n == 1 {
			_, _ = w.Write([]byte(page("next-cursor")))
			return
		}
		_, _ = w.Write([]byte(page("")))
	})
	if _, err := c.RootTraceCounts(context.Background(), from, to); err != nil {
		t.Fatal(err)
	}
	r1, r2 := (*reqs)[0], (*reqs)[1]
	if r1.URL.Path != "/api/public/v2/observations" || r1.Method != http.MethodGet {
		t.Errorf("요청 %s %s", r1.Method, r1.URL.Path)
	}
	q := r1.URL.Query()
	want := map[string]string{
		"isRootObservation": "true",
		"fromStartTime":     "2026-12-22T00:00:00Z",
		"toStartTime":       "2026-12-23T00:00:00Z",
		"fields":            "core,trace_context",
		"limit":             "1000",
	}
	for k, v := range want {
		if q.Get(k) != v {
			t.Errorf("%s = %q, want %q", k, q.Get(k), v)
		}
	}
	if q.Has("cursor") {
		t.Error("첫 요청에 cursor가 있음")
	}
	if got := r2.URL.Query().Get("cursor"); got != "next-cursor" {
		t.Errorf("두 번째 요청 cursor = %q", got)
	}
	if u, p, ok := r1.BasicAuth(); !ok || u != "pk" || p != "sk" {
		t.Error("Basic 인증이 없거나 다름")
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestEndpointChecks(t *testing.T) {
	tests := []struct {
		name string
		c    Client
	}{
		{"키 없음", Client{BaseURL: "http://127.0.0.1:3000"}},
		{"스킴 없음", Client{BaseURL: "127.0.0.1:3000", PublicKey: "a", SecretKey: "b"}},
		{"원격 평문 http", Client{BaseURL: "http://langfuse.example.com", PublicKey: "a", SecretKey: "b"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.c.HTTP = &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
				t.Error("검사에 걸려야 하는데 요청이 나감")
				return nil, errors.New("요청 금지")
			})}
			if _, err := tt.c.RootTraceCounts(context.Background(), from, to); err == nil {
				t.Fatal("오류가 없음")
			}
		})
	}
}

func TestRetryAfterHonorsContext(t *testing.T) {
	c, _ := serve(t, func(_ int, w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Retry-After", "3600")
		w.WriteHeader(http.StatusTooManyRequests)
	})
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	if _, err := c.RootTraceCounts(ctx, from, to); err == nil {
		t.Fatal("오류가 없음")
	}
}

func TestRetryAfterParse(t *testing.T) {
	for in, want := range map[string]time.Duration{"2": 2 * time.Second, "0": 0, "": time.Second, "abc": time.Second, "-1": time.Second} {
		if got := retryAfter(in); got != want {
			t.Errorf("retryAfter(%q) = %v, want %v", in, got, want)
		}
	}
}
