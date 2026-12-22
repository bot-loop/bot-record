package otelrecord

import (
	"context"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"go.opentelemetry.io/otel/attribute"
)

// 규약 판을 올릴 때 이 테스트를 고치게 해 갱신을 리뷰에서 드러낸다.
func TestSemconvPinned(t *testing.T) {
	if SemconvGenAI != "semantic-conventions-genai v0.1.0" {
		t.Errorf("SemconvGenAI = %q", SemconvGenAI)
	}
	if len(renamed) != 0 {
		t.Errorf("v0.1.0에서는 이름 대응 표가 비어 있어야 함: %v", renamed)
	}
	if got := otelKey("gen_ai.request.model"); got != "gen_ai.request.model" {
		t.Errorf("otelKey = %q", got)
	}
}

// renamed를 바꾸므로 t.Parallel()을 쓰지 않는다.
func TestRenamedApplied(t *testing.T) {
	renamed["bot.task_key"] = "bot.task"
	t.Cleanup(func() { delete(renamed, "bot.task_key") })

	sr, tr := newTracer()
	mustEmit(t, context.Background(), tr, validRun())
	root := byName(t, sr, "invoke_agent review-bot")
	wantAttr(t, root, "bot.task", attribute.StringValue("PROJ-1"))
	noAttr(t, root, "bot.task_key")
}

var semconvName = regexp.MustCompile(`^(gen_ai|langfuse)\.[a-z0-9_.]+$`)

func TestSemconvNamePattern(t *testing.T) {
	for v, want := range map[string]bool{
		"gen_ai.x2":                 true,
		"gen_ai.usage.input_tokens": true,
		"langfuse.v4.trace":         true,
		"bot.x2":                    false,
		"gen_ai.":                   false,
	} {
		if got := semconvName.MatchString(v); got != want {
			t.Errorf("%q = %v, 기대 %v", v, got, want)
		}
	}
}

// 규약 이름은 변환 계층(semconv.go)과 record의 속성 정의(record.go)에만 적는다.
func TestSemconvNamesInOneFile(t *testing.T) {
	found := map[string]int{"otelrecord/semconv.go": 0, "record/record.go": 0}
	root := ".."
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if path != root && (strings.HasPrefix(d.Name(), ".") || d.Name() == "testdata") {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		fset := token.NewFileSet()
		f, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			return err
		}
		ast.Inspect(f, func(n ast.Node) bool {
			lit, ok := n.(*ast.BasicLit)
			if !ok || lit.Kind != token.STRING {
				return true
			}
			v, err := strconv.Unquote(lit.Value)
			if err != nil || !semconvName.MatchString(v) {
				return true
			}
			if _, ok := found[rel]; !ok {
				t.Errorf("%s: 규약 이름 %q는 otelrecord/semconv.go에 둘 것", fset.Position(lit.Pos()), v)
				return true
			}
			found[rel]++
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for file, n := range found {
		if n == 0 {
			t.Errorf("%s에서 규약 이름을 찾지 못함. 검사 대상 경로를 확인할 것", file)
		}
	}
}
