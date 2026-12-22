package baseline

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
)

// PRActivity는 검토 요청 하나에서 센 사람의 개입이다.
type PRActivity struct {
	HumanReviews, HumanCommits, ReworkComments int
}

// GitHub은 PR 활동 조회다. bots에 든 작성자는 사람으로 세지 않는다.
type GitHub interface {
	PRActivity(ctx context.Context, repo string, pr int, bots []string) (PRActivity, error)
}

// DefaultBots는 사람이 아닌 작성자 기본 목록이다. 팩토리가 커밋하는 계정은 호출하는 쪽이 더한다.
var DefaultBots = []string{"github-actions[bot]"}

// ReworkMarker는 사람이 봇에게 다시 하라고 쓰는 댓글의 첫 단어다.
const ReworkMarker = "/rework"

// REST는 GitHub REST API로 조회하는 GitHub 구현이다.
type REST struct {
	BaseURL string // 비면 https://api.github.com
	Token   string
	Client  *http.Client // nil이면 http.DefaultClient
}

type author struct {
	Login string `json:"login"`
}

type review struct {
	User  author `json:"user"`
	State string `json:"state"`
}

type commit struct {
	Author *author `json:"author"`
	Commit struct {
		Author struct {
			Name string `json:"name"`
		} `json:"author"`
	} `json:"commit"`
}

type comment struct {
	User author `json:"user"`
	Body string `json:"body"`
}

// PRActivity는 리뷰, 커밋, 댓글을 읽어 사람 몫만 센다.
// 커밋은 작성자 로그인이 없으면(이메일이 계정에 안 묶임) 커밋에 적힌 작성자 이름으로 판정한다.
func (g REST) PRActivity(ctx context.Context, repo string, pr int, bots []string) (PRActivity, error) {
	var a PRActivity
	base := fmt.Sprintf("/repos/%s/pulls/%d", repo, pr)

	reviews, err := pages[review](ctx, g, base+"/reviews")
	if err != nil {
		return PRActivity{}, err
	}
	for _, r := range reviews {
		if r.State != "PENDING" && !slices.Contains(bots, r.User.Login) {
			a.HumanReviews++
		}
	}

	commits, err := pages[commit](ctx, g, base+"/commits")
	if err != nil {
		return PRActivity{}, err
	}
	for _, c := range commits {
		who := c.Commit.Author.Name
		if c.Author != nil && c.Author.Login != "" {
			who = c.Author.Login
		}
		if !slices.Contains(bots, who) {
			a.HumanCommits++
		}
	}

	comments, err := pages[comment](ctx, g, fmt.Sprintf("/repos/%s/issues/%d/comments", repo, pr))
	if err != nil {
		return PRActivity{}, err
	}
	for _, c := range comments {
		if !slices.Contains(bots, c.User.Login) && strings.HasPrefix(strings.TrimSpace(c.Body), ReworkMarker) {
			a.ReworkComments++
		}
	}
	return a, nil
}

const perPage = 100

// pages는 목록 API를 끝 쪽까지 읽어 이어 붙인다.
func pages[T any](ctx context.Context, g REST, path string) ([]T, error) {
	base := g.BaseURL
	if base == "" {
		base = "https://api.github.com"
	}
	client := g.Client
	if client == nil {
		client = http.DefaultClient
	}
	var all []T
	for page := 1; ; page++ {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, fmt.Sprintf("%s%s?per_page=%d&page=%d", base, path, perPage, page), nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("Accept", "application/vnd.github+json")
		if g.Token != "" {
			req.Header.Set("Authorization", "Bearer "+g.Token)
		}
		resp, err := client.Do(req)
		if err != nil {
			return nil, fmt.Errorf("GET %s: %w", path, err)
		}
		var batch []T
		if resp.StatusCode != http.StatusOK {
			err = fmt.Errorf("GET %s: HTTP %d", path, resp.StatusCode)
		} else {
			err = json.NewDecoder(resp.Body).Decode(&batch)
		}
		if err = errors.Join(err, resp.Body.Close()); err != nil {
			return nil, err
		}
		all = append(all, batch...)
		if len(batch) < perPage {
			return all, nil
		}
	}
}

// Interventions는 사람 개입 합계다. 조회에 실패했거나 PR 번호가 없는 일감은 합계와 일감 수에서 빠지고 Failed로 센다.
type Interventions struct {
	Tickets                           int // 합계에 든 일감 수
	Failed                            int // 합계에서 뺀 일감 수
	Reruns, Reviews, Commits, Reworks int
	FailedTasks                       []string
}

// Total은 개입 합계다.
func (i Interventions) Total() int { return i.Reruns + i.Reviews + i.Commits + i.Reworks }

// String은 "합 5 / 일감 4 (일감당 1.25), 조회 실패 1"를 돌려준다. 일감이 0이면 표본 없음이다.
func (i Interventions) String() string {
	s := "표본 없음"
	if i.Tickets > 0 {
		s = fmt.Sprintf("일감당 %.2f", float64(i.Total())/float64(i.Tickets))
	}
	return fmt.Sprintf("합 %d / 일감 %d (%s), 조회 실패 %d", i.Total(), i.Tickets, s, i.Failed)
}

// Summarize는 일감마다 GitHub 활동을 조회해 저널의 재실행 수와 합친다.
func Summarize(ctx context.Context, gh GitHub, tickets []Ticket, bots []string) Interventions {
	var out Interventions
	for _, t := range tickets {
		var a PRActivity
		err := errors.New("PR 번호 없음")
		if t.PR > 0 {
			a, err = gh.PRActivity(ctx, t.Repo, t.PR, bots)
		}
		if err != nil {
			out.Failed++
			out.FailedTasks = append(out.FailedTasks, t.TaskID)
			continue
		}
		out.Tickets++
		out.Reruns += t.Reruns
		out.Reviews += a.HumanReviews
		out.Commits += a.HumanCommits
		out.Reworks += a.ReworkComments
	}
	return out
}
