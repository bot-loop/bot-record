// Package langfuse는 Langfuse 공개 API를 읽는 최소 클라이언트다. 기록 송신은 otelrecord가 맡고,
// 여기서는 대사에 필요한 조회만 한다.
package langfuse

import (
	"errors"
	"fmt"
	"net/http"
	"net/netip"
	"net/url"
)

// DefaultMaxPages는 Client.MaxPages가 0일 때 한 조회에서 읽는 최대 페이지 수다.
const DefaultMaxPages = 50

// Client는 Langfuse 공개 API 접속 정보다. 인증은 HTTP Basic(공개 키:비밀 키)이다.
type Client struct {
	BaseURL   string // 예: http://127.0.0.1:3000
	PublicKey string
	SecretKey string
	HTTP      *http.Client // nil이면 http.DefaultClient
	MaxPages  int          // 0이면 DefaultMaxPages. 넘으면 오류(잘린 수로 대사하지 않음)
}

func (c *Client) httpClient() *http.Client {
	if c.HTTP != nil {
		return c.HTTP
	}
	return http.DefaultClient
}

func (c *Client) maxPages() int {
	if c.MaxPages > 0 {
		return c.MaxPages
	}
	return DefaultMaxPages
}

// endpoint는 API 경로의 전체 주소를 만든다. 인증 값이 평문으로 사내 밖에 나가지 않도록
// http는 루프백에만 허용한다.
func (c *Client) endpoint(path string) (*url.URL, error) {
	if c.PublicKey == "" || c.SecretKey == "" {
		return nil, errors.New("langfuse 공개 키와 비밀 키가 필요함")
	}
	u, err := url.Parse(c.BaseURL)
	if err != nil {
		return nil, fmt.Errorf("langfuse 주소 해석 실패: %w", err)
	}
	switch {
	case u.Scheme != "http" && u.Scheme != "https":
		return nil, errors.New("langfuse 주소 스킴은 http 또는 https")
	case u.Scheme == "http" && !isLoopback(u.Hostname()):
		return nil, errors.New("평문 http는 루프백 주소에만 허용")
	}
	return u.JoinPath(path), nil
}

func isLoopback(host string) bool {
	if host == "localhost" {
		return true
	}
	a, err := netip.ParseAddr(host)
	return err == nil && a.IsLoopback()
}
