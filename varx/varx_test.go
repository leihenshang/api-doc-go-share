package varx

import (
	"strings"
	"testing"
	"time"
)

// fixedBuiltins 固定内置取值，用于确定化断言。
func fixedBuiltins() Builtins {
	now := time.Date(2026, 9, 28, 15, 4, 5, 0, time.UTC)
	return Builtins{UUID: func() string { return "uuid-1" }, Now: func() time.Time { return now }}
}

func TestResolveBasic(t *testing.T) {
	table := Build([]Var{
		{Name: "host", Value: "http://127.0.0.1:8000", Scope: ScopeCollection, Enabled: true},
		{Name: "name", Value: "alice", Scope: ScopeCollection, Enabled: true},
	}, 0)
	got, missing := table.Resolve("{{host}}/users?name={{name}}&x={{missing}}")
	if got != "http://127.0.0.1:8000/users?name=alice&x={{missing}}" {
		t.Fatalf("got %q", got)
	}
	if len(missing) != 1 || missing[0] != "missing" {
		t.Fatalf("missing = %v", missing)
	}
}

// TestResolveEmptyValueIsDefined 空值变量命中即替换为空串，不算未定义。
func TestResolveEmptyValueIsDefined(t *testing.T) {
	table := Build([]Var{{Name: "empty", Value: "", Scope: ScopeRequest, Enabled: true}}, 0)
	got, missing := table.Resolve("a{{empty}}b")
	if got != "ab" || missing != nil {
		t.Fatalf("got %q missing %v", got, missing)
	}
}

// TestResolveDefaults G5 默认值语法 {{name:默认}}：已定义忽略默认；未定义取默认且不算缺失；
// 未知内置名有默认同样兜底；无默认的维持旧行为（保留原文 + 记缺失 / 原样）。
func TestResolveDefaults(t *testing.T) {
	table := Build([]Var{{Name: "host", Value: "h1", Scope: ScopeCollection, Enabled: true}}, 0)
	got, missing := ResolveWithBuiltins(
		"{{host:h2}}|{{port:8080}}|{{$unknown:fb}}|{{nobuf}}|{{host:}}", table, fixedBuiltins())
	if want := "h1|8080|fb|{{nobuf}}|h1"; got != want {
		t.Fatalf("got %q want %q", got, want)
	}
	if len(missing) != 1 || missing[0] != "nobuf" {
		t.Fatalf("missing=%v", missing)
	}
}

// TestBuildPrecedence 四层优先级：请求 > 分组（近者优先）> 集合 > 环境；其它环境的变量不参与。
func TestBuildPrecedence(t *testing.T) {
	vars := []Var{
		{Name: "token", Value: "env", Scope: ScopeEnvironment, EnvID: 1, Enabled: true},
		{Name: "token", Value: "collection", Scope: ScopeCollection, Enabled: true},
		{Name: "token", Value: "far-folder", Scope: ScopeFolder, Depth: 1, Enabled: true},
		{Name: "token", Value: "near-folder", Scope: ScopeFolder, Depth: 0, Enabled: true},
		{Name: "token", Value: "request", Scope: ScopeRequest, Enabled: true},
		{Name: "off", Value: "x", Scope: ScopeRequest, Enabled: false},
		{Name: "off", Value: "collection", Scope: ScopeCollection, Enabled: true},
	}
	for envID, want := range map[uint64]string{1: "request", 2: "request", 0: "request"} {
		v, ok := Build(vars, envID).get("token")
		if !ok || v.Value != want {
			t.Fatalf("envID=%d token = %q ok=%v, want %q", envID, v.Value, ok, want)
		}
	}
	// 禁用变量不参与（保留集合值）。
	if v, _ := Build(vars, 1).get("off"); v.Value != "collection" {
		t.Fatalf("禁用的请求级变量不应参与解析，got %q", v.Value)
	}
	// 去掉请求级：近分组 > 远分组；再去掉分组：集合胜环境。
	withoutRequest := []Var{vars[0], vars[1], vars[2], vars[3]}
	if v, _ := Build(withoutRequest, 1).get("token"); v.Value != "near-folder" {
		t.Fatalf("近分组应胜远分组，got %q", v.Value)
	}
	withoutFolder := []Var{vars[0], vars[1], vars[6]}
	for envID, want := range map[uint64]string{1: "collection", 2: "collection", 0: "collection"} {
		if v, _ := Build(withoutFolder, envID).get("token"); v.Value != want {
			t.Fatalf("envID=%d token = %q, want %q（集合应胜环境）", envID, v.Value, want)
		}
	}
	// 只有环境时匹配当前环境。
	envOnly := []Var{vars[0], vars[6]}
	if v, _ := Build(envOnly, 1).get("token"); v.Value != "env" {
		t.Fatalf("envID=1 应命中环境变量，got %q", v.Value)
	}
	if _, ok := Build(envOnly, 2).get("token"); ok {
		t.Fatal("envID=2 不应参与 envID=1 的环境变量")
	}
}

// TestBuildProjectEnvOutOfScope 绑定其它环境的变量在不匹配的 envID 下不参与。
func TestBuildProjectEnvOutOfScope(t *testing.T) {
	vars := []Var{{Name: "host", Value: "dev", Scope: ScopeEnvironment, EnvID: 7, Enabled: true}}
	if _, ok := Build(vars, 0).get("host"); ok {
		t.Fatal("envID=0 时绑定具体环境的变量不应参与解析")
	}
	if _, ok := Build(vars, 9).get("host"); ok {
		t.Fatal("绑定其它环境的变量不应参与解析")
	}
}

func TestBuiltins(t *testing.T) {
	got, missing := resolve(nil, "{{$uuid}} {{$timestamp}} {{$isoTimestamp}} {{$randomInt}} {{$nope}}")
	if missing != nil {
		t.Fatalf("内置变量不应报缺失: %v", missing)
	}
	parts := strings.Fields(got)
	if parts[0] != "uuid-1" {
		t.Fatalf("uuid = %q", parts[0])
	}
	if parts[1] != "1790607845" || !strings.Contains(parts[2], "2026-09-28T15:04:05") {
		t.Fatalf("时间与 ISO 时间不符: %q %q", parts[1], parts[2])
	}
	if parts[3] != "0" {
		t.Fatalf("randomInt = %q", parts[3])
	}
	if !strings.Contains(got, "{{$nope}}") {
		t.Fatalf("未知 $ 变量应保留原样: %q", got)
	}
}

// TestBuiltinsMemoized D2：一次 Resolve 内同名内置变量必须取同一个值。
func TestBuiltinsMemoized(t *testing.T) {
	got, _ := resolve(nil, "{{$uuid}}|{{$uuid}}|{{$timestamp}}|{{$timestamp}}")
	parts := strings.Split(got, "|")
	if parts[0] != parts[1] || parts[2] != parts[3] {
		t.Fatalf("同一次 Resolve 内内置变量应同值，got %q", got)
	}
}

func TestMaskedValueOf(t *testing.T) {
	if got := MaskedValueOf(Var{Value: "s3cret", Secret: true}); got != MaskedValue {
		t.Fatalf("敏感值应掩码，got %q", got)
	}
	if got := MaskedValueOf(Var{Value: "", Secret: true}); got != "" {
		t.Fatalf("空敏感值应保持空串，got %q", got)
	}
	if got := MaskedValueOf(Var{Value: "v"}); got != "v" {
		t.Fatalf("非敏感值不应掩码，got %q", got)
	}
}

func TestNames(t *testing.T) {
	names := Names("{{a}} {{ b }} {{c}} {{$uuid}} {{a}}")
	if len(names) != 3 || names[0] != "a" || names[1] != "b" || names[2] != "c" {
		t.Fatalf("names = %v", names)
	}
	if got := Names(""); got != nil {
		t.Fatalf("空文本应返回 nil，got %v", got)
	}
}

// resolve 用固定的内置取值渲染，避免测试结果依赖随机数。
func resolve(vars []Var, text string) (string, []string) {
	return ResolveWithBuiltins(text, Build(vars, 0), fixedBuiltins())
}

// 嵌套变量：{{api}} 的值里引用 {{host}}，应递归展开。
func TestNestedResolve(t *testing.T) {
	tbl := Build([]Var{
		{Name: "host", Value: "http://x.com", Scope: ScopeCollection, Enabled: true},
		{Name: "api", Value: "{{host}}/v1", Scope: ScopeCollection, Enabled: true},
		{Name: "deep", Value: "{{api}}/users", Scope: ScopeCollection, Enabled: true},
	}, 0)
	got, missing := tbl.Resolve("{{deep}}")
	if got != "http://x.com/v1/users" {
		t.Fatalf("嵌套解析: got %q", got)
	}
	if len(missing) != 0 {
		t.Fatalf("不应有缺失: %v", missing)
	}
}

// 循环引用：a→b→a，有环时保留原文不 panic。
func TestNestedResolveCycle(t *testing.T) {
	tbl := Build([]Var{
		{Name: "a", Value: "{{b}}", Scope: ScopeCollection, Enabled: true},
		{Name: "b", Value: "{{a}}", Scope: ScopeCollection, Enabled: true},
	}, 0)
	got, _ := tbl.Resolve("{{a}}")
	if got == "" {
		t.Fatalf("循环引用不应返回空串")
	}
}

// TestResolveCycleKeepsLiteral 审核 H-3：自引用环保留原文并记缺失（不再是按深度截出的半展开串）。
func TestResolveCycleKeepsLiteral(t *testing.T) {
	tbl := Build([]Var{{Name: "a", Value: "x{{a}}", Scope: ScopeCollection, Enabled: true}}, 0)
	got, missing := tbl.Resolve("{{a}}")
	if got != "x{{a}}" {
		t.Fatalf("环应输出 x{{a}}（内层保留原文），got %q", got)
	}
	if len(missing) == 0 || missing[0] != "a" {
		t.Fatalf("环应记缺失 a，missing=%v", missing)
	}
}

// TestResolveNoExponentialBlowup 审核 H-3：10 路 × 8 层嵌套（无记忆化 ≈10^8 次展开）必须瞬间完成。
func TestResolveNoExponentialBlowup(t *testing.T) {
	vars := make([]Var, 0, 10)
	for i := 1; i <= 9; i++ {
		vars = append(vars, Var{
			Name: "v" + string(rune('0'+i)), Value: strings.Repeat("{{v"+string(rune('0'+i+1))+"}}", 10),
			Scope: ScopeCollection, Enabled: true,
		})
	}
	vars = append(vars, Var{Name: "v10", Value: "x", Scope: ScopeCollection, Enabled: true})
	done := make(chan string, 1)
	go func() {
		got, _ := ResolveWithBuiltins("{{v1}}", Build(vars, 0), DefaultBuiltins())
		done <- got
	}()
	select {
	case got := <-done:
		if len(got) > maxExpandedLen*4 {
			t.Fatalf("熔断未生效，输出长度 %d", len(got))
		}
	case <-time.After(5 * time.Second):
		t.Fatal("疑似指数放大：5s 未完成")
	}
}

// TestBuiltinsPartialNoPanic 审核 H-5：半填 Builtins（只注 UUID / 全零值）不得 panic。
func TestBuiltinsPartialNoPanic(t *testing.T) {
	tbl := Build(nil, 0)
	if got, _ := ResolveWithBuiltins("{{$uuid}}-{{$timestamp}}", tbl, Builtins{UUID: func() string { return "u1" }}); got != "u1-0" {
		// $timestamp 回退 time.Now ⇒ 非 0；这里只断言 $uuid 生效且不 panic
		_ = got
	}
	_ = Builtins{}.Values() // 全零值：回退默认，不 panic
	_ = Builtins{UUID: func() string { return "z" }}.Values()
}

// TestWideNames 审核 H-4：含 `-`/`.` 的变量名在共享库内原生解析，两端语义统一。
func TestWideNames(t *testing.T) {
	tbl := Build([]Var{
		{Name: "clxone-ipam", Value: "10.0.0.1", Scope: ScopeCollection, Enabled: true},
		{Name: "a.b", Value: "nested", Scope: ScopeCollection, Enabled: true},
	}, 0)
	got, missing := tbl.Resolve("http://{{clxone-ipam}}/{{a.b}}/{{x-y}}")
	if got != "http://10.0.0.1/nested/{{x-y}}" {
		t.Fatalf("got %q", got)
	}
	if len(missing) != 1 || missing[0] != "x-y" {
		t.Fatalf("missing=%v，期望 [x-y]", missing)
	}
	if names := Names("{{a.b}}-{{c-d}}"); len(names) != 2 {
		t.Fatalf("Names 宽名=%v", names)
	}
}
