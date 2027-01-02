package tools

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestBuiltinsCoverTheBasics(t *testing.T) {
	r := Builtins()
	names := r.Names()
	if len(names) != 2 || names[0] != "calc" || names[1] != "now" {
		t.Fatalf("注册表内容不对：%v", names)
	}
	defs := r.Definitions(nil)
	if len(defs) != 2 || defs[0].Type != "function" || defs[0].Function.Name == "" {
		t.Fatalf("schema 生成不对：%#v", defs)
	}
	for _, d := range defs {
		var schema map[string]any
		if err := json.Unmarshal(d.Function.Parameters, &schema); err != nil {
			t.Fatalf("%s 的 parameters 不是合法 JSON：%v", d.Function.Name, err)
		}
		if schema["type"] != "object" {
			t.Fatalf("%s 的 parameters 必须是 object schema", d.Function.Name)
		}
	}
}

func TestNowToolUsesTheEnvClock(t *testing.T) {
	r := Builtins()
	fixed := time.Date(2026, 10, 13, 9, 8, 7, 0, time.UTC)
	res, err := r.Call(context.Background(), "now", nil, &Env{Now: fixed}, 0)
	if err != nil {
		t.Fatalf("now: %v", err)
	}
	if !strings.Contains(res.Text, "2026-10-13 09:08:07") || !strings.Contains(res.Text, "星期二") {
		t.Fatalf("时间格式不对：%q", res.Text)
	}
}

func TestCalcEvaluatesArithmetic(t *testing.T) {
	r := Builtins()
	cases := map[string]string{
		`{"expr":"1+2*3"}`:         "7",
		`{"expr":"(1234*56+7)/8"}`: "8638.875",
		`{"expr":"10%3"}`:          "1",
		`{"expr":"-2 + 5"}`:        "3",
	}
	for raw, want := range cases {
		res, err := r.Call(context.Background(), "calc", json.RawMessage(raw), nil, 0)
		if err != nil {
			t.Fatalf("%s: %v", raw, err)
		}
		if !strings.HasSuffix(res.Text, "= "+want) {
			t.Fatalf("%s → %q，期望结尾 %q", raw, res.Text, want)
		}
	}
}

func TestCalcRejectsAnythingButArithmetic(t *testing.T) {
	r := Builtins()
	for _, raw := range []string{
		`{"expr":"1/0"}`,
		`{"expr":"a+b"}`,
		`{"expr":"len([]int{1})"}`,
		`{"expr":""}`,
		`not json`,
	} {
		if _, err := r.Call(context.Background(), "calc", json.RawMessage(raw), nil, 0); err == nil {
			t.Fatalf("%s 应被拒绝", raw)
		}
	}
}

func TestResultIsTruncated(t *testing.T) {
	r := Builtins()
	res, err := r.Call(context.Background(), "now", nil, &Env{}, 5)
	if err != nil {
		t.Fatalf("now: %v", err)
	}
	if !res.Truncated || !strings.Contains(res.Text, "已截断") {
		t.Fatalf("超长结果应被截断：%+v", res)
	}
}

func TestUnknownTool(t *testing.T) {
	r := Builtins()
	if _, err := r.Call(context.Background(), "nope", nil, nil, 0); err == nil {
		t.Fatal("未知工具应报错")
	}
}

func TestDefinitionsFilter(t *testing.T) {
	r := Builtins()
	only := r.Definitions(func(t Tool) bool { return t.Name() == "now" })
	if len(only) != 1 || only[0].Function.Name != "now" {
		t.Fatalf("过滤没生效：%#v", only)
	}
}
func TestCallValidatesRequiredArguments(t *testing.T) {
	r := Builtins()
	if _, err := r.Call(context.Background(), "calc", json.RawMessage(`{}`), nil, 0); err == nil {
		t.Fatal("missing required expr must be rejected before Run")
	}
	if _, err := r.Call(context.Background(), "calc", json.RawMessage(`[]`), nil, 0); err == nil {
		t.Fatal("non-object arguments must be rejected")
	}
}

func TestCallRejectsDangerousWithoutAdmin(t *testing.T) {
	r := New()
	r.Register(stubTool{name: "danger", risk: Dangerous, params: `{"type":"object"}`})
	if _, err := r.Call(context.Background(), "danger", nil, &Env{}, 0); err == nil {
		t.Fatal("dangerous tool without admin must be rejected")
	}
	if _, err := r.Call(context.Background(), "danger", nil, &Env{IsAdmin: true}, 0); err != nil {
		t.Fatalf("admin call: %v", err)
	}
}

func TestCallTimesOutSlowTool(t *testing.T) {
	r := New()
	r.Register(stubTool{name: "slow", risk: ReadOnly, params: `{"type":"object"}`, run: func(ctx context.Context) (Result, error) {
		<-ctx.Done()
		return Result{}, ctx.Err()
	}})
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Millisecond)
	defer cancel()
	if _, err := r.Call(ctx, "slow", nil, &Env{}, 0); err == nil {
		t.Fatal("slow tool should fail on context deadline")
	}
}

type stubTool struct {
	name   string
	risk   Risk
	params string
	run    func(context.Context) (Result, error)
}

func (s stubTool) Name() string        { return s.name }
func (s stubTool) Description() string { return s.name }
func (s stubTool) Parameters() json.RawMessage {
	if s.params == "" {
		return json.RawMessage(`{"type":"object"}`)
	}
	return json.RawMessage(s.params)
}
func (s stubTool) Risk() Risk    { return s.risk }
func (s stubTool) Group() string { return "util" }
func (s stubTool) Run(ctx context.Context, _ json.RawMessage, _ *Env) (Result, error) {
	if s.run != nil {
		return s.run(ctx)
	}
	return Result{Text: "ok"}, nil
}
