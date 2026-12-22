package reconcile

import (
	"context"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	"github.com/bot-loop/bot-record/langfuse"
)

func TestLangfuseTraces(t *testing.T) {
	var n int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n++
		if got := r.URL.Query().Get("fromStartTime"); got != "2026-12-22T00:00:00Z" {
			t.Errorf("fromStartTime = %q", got)
		}
		if got := r.URL.Query().Get("toStartTime"); got != "2026-12-23T00:00:00Z" {
			t.Errorf("toStartTime = %q", got)
		}
		if n == 1 {
			_, _ = w.Write([]byte(`{"data":[{"traceId":"a","traceName":"review","startTime":"2026-12-22T01:00:00.000Z"}],"meta":{"cursor":"c"}}`))
			return
		}
		_, _ = w.Write([]byte(`{"data":[{"traceId":"b","traceName":"review","startTime":"2026-12-22T02:00:00.000Z"}],"meta":{}}`))
	}))
	defer srv.Close()
	client := &langfuse.Client{BaseURL: srv.URL, PublicKey: "pk", SecretKey: "sk"}
	d, err := ParseDay("2026-12-22")
	if err != nil {
		t.Fatal(err)
	}

	got, err := LangfuseTraces{Client: client}.CountTraces(context.Background(), d)
	if err != nil || !reflect.DeepEqual(got, map[string]int{"review": 2}) {
		t.Fatalf("got %v, %v", got, err)
	}

	// MaxPages는 호출자의 Client를 바꾸지 않고 이번 조회에만 적용된다.
	n = 0
	if _, err := (LangfuseTraces{Client: client, MaxPages: 1}).CountTraces(context.Background(), d); err == nil {
		t.Fatal("MaxPages 1인데 오류가 없음")
	}
	if client.MaxPages != 0 {
		t.Errorf("Client.MaxPages가 바뀜: %d", client.MaxPages)
	}
}
