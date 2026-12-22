package langfuse

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const observationsPath = "/api/public/v2/observations"

type observationsPage struct {
	Data []struct {
		TraceID   string `json:"traceId"`
		TraceName string `json:"traceName"`
		StartTime string `json:"startTime"`
	} `json:"data"`
	Meta struct {
		Cursor string `json:"cursor"`
	} `json:"meta"`
}

// RootTraceCounts는 [from, to) 사이에 시작한 루트 observation을 모두 읽어
// traceName별 서로 다른 traceId 수를 돌려준다. traceName이 빈 루트는 "" 키로 센다.
//
// 재시도가 같은 trace에 원격 부모로 붙으면 루트 observation이 trace보다 많아지므로
// observation 수가 아니라 traceId를 직접 센다.
func (c *Client) RootTraceCounts(ctx context.Context, from, to time.Time) (map[string]int, error) {
	seen := map[string]map[string]struct{}{}
	cursor := ""
	for page := 1; ; page++ {
		p, err := c.fetchPage(ctx, from, to, cursor)
		if err != nil {
			return nil, err
		}
		for _, o := range p.Data {
			if o.TraceID == "" {
				return nil, errors.New("응답에 traceId가 없는 observation이 있음")
			}
			start, err := time.Parse(time.RFC3339Nano, o.StartTime)
			if err != nil {
				return nil, fmt.Errorf("observation의 startTime %q 해석 실패: %w", o.StartTime, err)
			}
			// toStartTime이 포함 경계인지 문서에 없어 직접 거른다.
			if !start.Before(to) {
				continue
			}
			if seen[o.TraceName] == nil {
				seen[o.TraceName] = map[string]struct{}{}
			}
			seen[o.TraceName][o.TraceID] = struct{}{}
		}
		// 빈 페이지에도 커서가 올 수 있어 데이터 유무가 아니라 커서로만 끝을 정한다.
		if p.Meta.Cursor == "" {
			break
		}
		if page >= c.maxPages() {
			return nil, fmt.Errorf("페이지 %d개를 넘음, 수를 자를 수 없음", c.maxPages())
		}
		cursor = p.Meta.Cursor
	}
	out := make(map[string]int, len(seen))
	for name, ids := range seen {
		out[name] = len(ids)
	}
	return out, nil
}

func (c *Client) fetchPage(ctx context.Context, from, to time.Time, cursor string) (observationsPage, error) {
	u, err := c.endpoint(observationsPath)
	if err != nil {
		return observationsPage{}, err
	}
	q := url.Values{}
	q.Set("isRootObservation", "true")
	q.Set("fromStartTime", from.UTC().Format(time.RFC3339))
	q.Set("toStartTime", to.UTC().Format(time.RFC3339))
	q.Set("fields", "core,trace_context")
	q.Set("limit", "1000")
	if cursor != "" {
		q.Set("cursor", cursor)
	}
	u.RawQuery = q.Encode()

	var p observationsPage
	for attempt := 0; ; attempt++ {
		resp, err := c.get(ctx, u.String())
		if err != nil {
			return p, err
		}
		if resp.StatusCode == http.StatusTooManyRequests && attempt == 0 {
			wait := retryAfter(resp.Header.Get("Retry-After"))
			_ = resp.Body.Close()
			if err := sleep(ctx, wait); err != nil {
				return p, err
			}
			continue
		}
		return p, decode(resp, &p)
	}
}

func (c *Client) get(ctx context.Context, rawURL string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	req.SetBasicAuth(c.PublicKey, c.SecretKey)
	resp, err := c.httpClient().Do(req)
	if err != nil {
		// url.Error는 요청 주소를 담는다. 쿼리에는 비밀이 없지만 원인만 남긴다.
		var ue *url.Error
		if errors.As(err, &ue) {
			err = ue.Err
		}
		return nil, fmt.Errorf("langfuse 요청 실패: %w", err)
	}
	return resp, nil
}

func decode(resp *http.Response, v any) (err error) {
	defer func() { err = errors.Join(err, resp.Body.Close()) }()
	if resp.StatusCode/100 != 2 {
		return fmt.Errorf("langfuse 응답 %s", resp.Status)
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 64<<20)).Decode(v); err != nil {
		return fmt.Errorf("langfuse 응답 해석 실패: %w", err)
	}
	return nil
}

// retryAfter는 초 단위 Retry-After를 읽는다. 없거나 읽을 수 없으면 1초.
func retryAfter(h string) time.Duration {
	n, err := strconv.Atoi(strings.TrimSpace(h))
	if err != nil || n < 0 {
		return time.Second
	}
	return time.Duration(n) * time.Second
}

func sleep(ctx context.Context, d time.Duration) error {
	if d == 0 {
		return ctx.Err()
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}
