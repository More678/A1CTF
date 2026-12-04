package judgescript

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func run(t *testing.T, script string, ctx Context) (Result, error) {
	t.Helper()
	return Run(script, ctx, DefaultTimeout)
}

func TestRunAcceptAndReject(t *testing.T) {
	script := `function judge(ctx) { return ctx.flag === ctx.team_flag; }`

	res, err := run(t, script, Context{Flag: "flag{a}", TeamFlag: "flag{a}"})
	if err != nil || !res.Correct {
		t.Fatalf("expected AC, got correct=%v err=%v", res.Correct, err)
	}

	res, err = run(t, script, Context{Flag: "flag{b}", TeamFlag: "flag{a}"})
	if err != nil || res.Correct {
		t.Fatalf("expected WA, got correct=%v err=%v", res.Correct, err)
	}
}

func TestRunExposesAllContextFields(t *testing.T) {
	script := `function judge(ctx) {
		return ctx.flag === "f" && ctx.team_flag === "tf" && ctx.flag_template === "tpl" &&
			ctx.pool_flag === "pf" && ctx.team_id === 7 &&
			ctx.team_name === "tn" && ctx.team_hash === "th" && ctx.game_id === 3 &&
			ctx.challenge_id === 9 && ctx.submitter_id === "u";
	}`
	res, err := run(t, script, Context{
		Flag: "f", TeamFlag: "tf", FlagTemplate: "tpl", PoolFlag: "pf",
		TeamID: 7, TeamName: "tn", TeamHash: "th", GameID: 3, ChallengeID: 9, SubmitterID: "u",
	})
	if err != nil || !res.Correct {
		t.Fatalf("expected all ctx fields to match, got correct=%v err=%v", res.Correct, err)
	}
}

func TestRunThrow(t *testing.T) {
	_, err := run(t, `function judge(ctx) { throw new Error("boom"); }`, Context{})
	if err == nil || !strings.Contains(err.Error(), "boom") {
		t.Fatalf("expected thrown error, got %v", err)
	}
}

func TestRunTimeout(t *testing.T) {
	start := time.Now()
	_, err := Run(`function judge(ctx) { while (true) {} }`, Context{}, 100*time.Millisecond)
	if !errors.Is(err, ErrTimeout) {
		t.Fatalf("expected timeout, got %v", err)
	}
	if time.Since(start) > 2*time.Second {
		t.Fatalf("timeout took too long: %v", time.Since(start))
	}
}

func TestRunTopLevelTimeout(t *testing.T) {
	_, err := Run(`while (true) {} function judge(ctx) { return true; }`, Context{}, 100*time.Millisecond)
	if !errors.Is(err, ErrTimeout) {
		t.Fatalf("expected timeout, got %v", err)
	}
}

func TestRunDeepRecursion(t *testing.T) {
	_, err := run(t, `function f() { return f(); } function judge(ctx) { return f(); }`, Context{})
	if err == nil {
		t.Fatal("expected stack overflow error")
	}
}

func TestRunNonBoolean(t *testing.T) {
	for _, body := range []string{`return 1;`, `return "true";`, `return null;`, `return;`, `return {};`} {
		_, err := run(t, "function judge(ctx) { "+body+" }", Context{})
		if !errors.Is(err, ErrNonBooleanResult) {
			t.Fatalf("%q: expected ErrNonBooleanResult, got %v", body, err)
		}
	}
}

func TestRunMissingJudge(t *testing.T) {
	_, err := run(t, `function check(ctx) { return true; }`, Context{})
	if !errors.Is(err, ErrMissingJudgeFunc) {
		t.Fatalf("expected ErrMissingJudgeFunc, got %v", err)
	}
}

func TestConsoleLogCaptured(t *testing.T) {
	res, err := run(t, `function judge(ctx) { console.log("hello", 1, true); return true; }`, Context{})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Logs) != 1 || res.Logs[0] != "hello 1 true" {
		t.Fatalf("unexpected logs: %#v", res.Logs)
	}
}

func TestRunIsolatedBetweenCalls(t *testing.T) {
	script := `var counter = 0; function judge(ctx) { counter++; return counter === 1; }`
	for i := 0; i < 3; i++ {
		res, err := run(t, script, Context{})
		if err != nil || !res.Correct {
			t.Fatalf("run %d: state leaked between runs (correct=%v err=%v)", i, res.Correct, err)
		}
	}
}

func TestNoRequireOrNetwork(t *testing.T) {
	for _, name := range []string{"require", "fetch", "setTimeout", "process"} {
		res, err := run(t, "function judge(ctx) { return typeof "+name+" === 'undefined'; }", Context{})
		if err != nil || !res.Correct {
			t.Fatalf("%s should not be available (correct=%v err=%v)", name, res.Correct, err)
		}
	}
}

func TestValidate(t *testing.T) {
	if err := Validate(`function judge(ctx) { return true; }`); err != nil {
		t.Fatalf("valid script rejected: %v", err)
	}
	if err := Validate(`function judge(ctx) { return true; `); err == nil {
		t.Fatal("syntax error not detected")
	}
	if err := Validate(`var x = 1;`); !errors.Is(err, ErrMissingJudgeFunc) {
		t.Fatalf("expected ErrMissingJudgeFunc, got %v", err)
	}
	if err := Validate("   "); !errors.Is(err, ErrEmptyScript) {
		t.Fatalf("expected ErrEmptyScript, got %v", err)
	}
	big := "function judge(ctx) { return true; }\n//" + strings.Repeat("a", MaxScriptSize)
	if err := Validate(big); !errors.Is(err, ErrScriptTooLarge) {
		t.Fatalf("expected ErrScriptTooLarge, got %v", err)
	}
}

func TestUtils(t *testing.T) {
	mac := hmac.New(sha256.New, []byte("k"))
	mac.Write([]byte("abc"))
	expectedHmac := hex.EncodeToString(mac.Sum(nil))

	cases := map[string]string{
		`utils.md5("abc")`:              "900150983cd24fb0d6963f7d28e17f72",
		`utils.sha1("abc")`:             "a9993e364706816aba3e25717850c26c9cd0d89d",
		`utils.sha256("abc")`:           "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad",
		`utils.hmac_sha256("k", "abc")`: expectedHmac,
		`utils.base64_encode("abc")`:    "YWJj",
		`utils.base64_decode("YWJj")`:   "abc",
		`utils.hex_encode("abc")`:       "616263",
		`utils.hex_decode("616263")`:    "abc",
	}
	for expr, want := range cases {
		script := "function judge(ctx) { return " + expr + " === " + `"` + want + `"` + "; }"
		res, err := run(t, script, Context{})
		if err != nil || !res.Correct {
			t.Fatalf("%s: expected %s (correct=%v err=%v)", expr, want, res.Correct, err)
		}
	}

	_, err := run(t, `function judge(ctx) { return utils.hex_decode("zz") === ""; }`, Context{})
	if err == nil {
		t.Fatal("expected hex_decode to throw on invalid input")
	}
	res, err := run(t, `function judge(ctx) { try { utils.base64_decode("!!"); return false; } catch (e) { return true; } }`, Context{})
	if err != nil || !res.Correct {
		t.Fatalf("base64_decode error should be catchable in JS (correct=%v err=%v)", res.Correct, err)
	}
}

func TestRenderFlag(t *testing.T) {
	ctx := Context{TeamHash: "abc", TeamName: "Team A", GameID: 7}
	script := `function judge(ctx) { return ctx.flag === utils.render_flag("flag{[team_hash]_[game_id]_[team_name]}"); }`
	res, err := run(t, script, Context{Flag: "flag{abc_7_Team A}", TeamHash: ctx.TeamHash, TeamName: ctx.TeamName, GameID: ctx.GameID})
	if err != nil || !res.Correct {
		t.Fatalf("expected AC (correct=%v err=%v)", res.Correct, err)
	}
	// 随机变量无法在评测时还原，必须报错而不是原样比较
	for _, tpl := range []string{"flag{[uuid]}", "flag{[random_string_8]}"} {
		if _, err := RenderFlag(tpl, ctx); err == nil {
			t.Fatalf("%s: expected error", tpl)
		}
	}
	// 顶层调用（Inspect 阶段没有队伍信息）不应导致校验失败
	if err := Validate(`var X = utils.render_flag("flag{[team_hash]}"); function judge(ctx) { return true; }`); err != nil {
		t.Fatalf("validate: %v", err)
	}
}

// 前端内置的评测脚本模板，确保每个模板都能编译并按预期判定
func TestBuiltinTemplates(t *testing.T) {
	dir := filepath.Join("..", "..", "..", "clientapp", "utils", "judgeScriptTemplates")

	hmacFlag := func(teamHash string) string {
		mac := hmac.New(sha256.New, []byte("change-me"))
		mac.Write([]byte(teamHash))
		return "flag{" + hex.EncodeToString(mac.Sum(nil))[:16] + "}"
	}

	type tc struct {
		ctx  Context
		want bool
		part string
	}
	cases := map[string][]tc{
		"static": {
			{Context{Flag: " FLAG{Abc} ", FlagTemplate: "flag{abc}"}, true, ""},
			{Context{Flag: "flag{abc}", TeamFlag: "flag{team}", FlagTemplate: "flag{abc}"}, false, ""},
			{Context{Flag: "flag{TEAM}", TeamFlag: "flag{team}", FlagTemplate: "flag{abc}"}, true, ""},
		},
		"attachment_pool": {
			{Context{Flag: "flag{p1} ", PoolFlag: "flag{p1}"}, true, ""},
			{Context{Flag: "flag{p2}", PoolFlag: "flag{p1}"}, false, ""},
			{Context{Flag: "", PoolFlag: ""}, false, ""},
		},
		"hmac_team": {
			{Context{Flag: hmacFlag("hash-a"), TeamHash: "hash-a"}, true, ""},
			{Context{Flag: hmacFlag("hash-b"), TeamHash: "hash-a"}, false, ""},
		},
		"numeric_tolerance": {
			{Context{Flag: "flag{3.1416}"}, true, ""},
			{Context{Flag: "3.14159"}, true, ""},
			{Context{Flag: "flag{3.2}"}, false, ""},
			{Context{Flag: "flag{pi}"}, false, ""},
		},
		"hash": {
			{Context{Flag: "flag{example}"}, true, ""},
			{Context{Flag: "flag{wrong}"}, false, ""},
		},
		"regex": {
			{Context{Flag: "flag{0123456789abcdef0123456789abcdef}"}, true, ""},
			{Context{Flag: "flag{xyz}"}, false, ""},
		},
		"multi_flag": {
			{Context{Flag: "flag{intended}"}, true, ""},
			{Context{Flag: " flag{unintended} "}, true, ""},
			{Context{Flag: "flag{other}"}, false, ""},
		},
		"multi_part": {
			{Context{Flag: "flag{part_one}"}, true, "part1"},
			{Context{Flag: "flag{part_three} "}, true, "part3"},
			{Context{Flag: "flag{nope}"}, false, ""},
		},
		"multi_part_dynamic": {
			{Context{Flag: "flag{p4rt1_x} ", PartFlags: map[string]string{"part1": "flag{p4rt1_x}", "part2": "flag{part2_abc}"}}, true, "part1"},
			{Context{Flag: "flag{part2_abc}", PartFlags: map[string]string{"part1": "flag{p4rt1_x}", "part2": "flag{part2_abc}"}}, true, "part2"},
			{Context{Flag: "flag{part1_x}", PartFlags: map[string]string{"part1": "flag{p4rt1_x}", "part2": "flag{part2_abc}"}}, false, ""},
			{Context{Flag: "", PartFlags: map[string]string{}}, false, ""},
			{Context{Flag: "flag{x}"}, false, ""},
		},
	}

	for name, tcs := range cases {
		for _, lang := range []string{"zh", "en"} {
			path := filepath.Join(dir, name+"."+lang+".js")
			content, err := os.ReadFile(path)
			if err != nil {
				t.Fatalf("read template %s: %v", path, err)
			}
			script := string(content)
			if err := Validate(script); err != nil {
				t.Fatalf("template %s failed validation: %v", path, err)
			}
			for i, c := range tcs {
				res, err := run(t, script, c.ctx)
				if err != nil {
					t.Fatalf("template %s case %d: unexpected error %v", path, i, err)
				}
				if res.Correct != c.want {
					t.Fatalf("template %s case %d: got %v want %v", path, i, res.Correct, c.want)
				}
				if res.Part != c.part {
					t.Fatalf("template %s case %d: got part %q want %q", path, i, res.Part, c.part)
				}
			}
		}
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		name := strings.SplitN(e.Name(), ".", 2)[0]
		if _, ok := cases[name]; !ok {
			t.Fatalf("template %s has no test cases", e.Name())
		}
	}
}

func TestPartFlagTemplates(t *testing.T) {
	meta, err := Inspect(`const PARTS = [{ id: "a-1", ratio: 0.5, flag: "flag{a_[team_hash]}" }, { id: "b", ratio: 0.5 }];
function judge(ctx) { return ctx.part_flags["a-1"] === ctx.flag ? "a-1" : false; }`)
	if err != nil {
		t.Fatalf("inspect: %v", err)
	}
	if !meta.HasPartFlags() || meta.Parts[0].Flag != "flag{a_[team_hash]}" || meta.Parts[1].Flag != "" {
		t.Fatalf("unexpected meta %+v", meta)
	}
	if got := PartFlagEnvName("a-1"); got != "A1CTF_FLAG_A_1" {
		t.Fatalf("env name %q", got)
	}
	env := PartFlagEnv(map[string]string{"b": "2", "a-1": "1"})
	if len(env) != 2 || env[0] != [2]string{"A1CTF_FLAG_A_1", "1"} || env[1] != [2]string{"A1CTF_FLAG_B", "2"} {
		t.Fatalf("env %v", env)
	}

	for _, script := range []string{
		`const PARTS = [{ id: "a-1", ratio: 0.5 }, { id: "a_1", ratio: 0.5 }]; function judge(ctx) { return false; }`,
		`const PARTS = [{ id: "a", ratio: 1, flag: 123 }]; function judge(ctx) { return false; }`,
		`const PARTS = [{ id: "a", ratio: 1, flag: "x" }]; function judge(ctx) { return false; }`,
	} {
		if _, err := Inspect(script); err == nil {
			t.Fatalf("expected error for %s", script)
		}
	}
}

func TestFlagMeta(t *testing.T) {
	meta, err := Inspect(`const FLAG_TYPE = "dynamic"; const FLAG = "flag{[team_hash]}"; function judge(ctx) { return ctx.flag === ctx.flag_template; }`)
	if err != nil || meta.FlagType != FlagTypeDynamic || meta.Flag != "flag{[team_hash]}" {
		t.Fatalf("unexpected meta %+v err=%v", meta, err)
	}
	if meta, err := Inspect(`function judge(ctx) { return true; }`); err != nil || meta.FlagType != "" || meta.Flag != "" {
		t.Fatalf("expected empty flag meta, got %+v err=%v", meta, err)
	}
	for _, script := range []string{
		`const FLAG_TYPE = "pool"; function judge(ctx) { return true; }`,
		`const FLAG = "x"; function judge(ctx) { return true; }`,
		`const FLAG = 1234; function judge(ctx) { return true; }`,
		`const FLAG_TYPE = "attachment_pool"; const FLAG = "flag{abc}"; function judge(ctx) { return true; }`,
		`const FLAG_TYPE = "static"; const PARTS = [{ id: "a", ratio: 1, flag: "flag{a}" }]; function judge(ctx) { return false; }`,
	} {
		if _, err := Inspect(script); err == nil {
			t.Fatalf("expected error for %s", script)
		}
	}
}

func TestPartsMeta(t *testing.T) {
	script := `const PARTS = [{ id: "a", name: "A", ratio: 0.25 }, { id: "b", ratio: 0.75 }];
const DECAY = "part";
function judge(ctx) { return ctx.flag === "a" ? "a" : (ctx.flag === "b" ? "b" : (ctx.flag === "t" ? true : (ctx.flag === "x" ? "x" : false))); }`

	meta, err := Inspect(script)
	if err != nil {
		t.Fatalf("inspect: %v", err)
	}
	if len(meta.Parts) != 2 || meta.Parts[1].Name != "b" || meta.DecayMode != ModePart || meta.BloodMode != ModeWhole {
		t.Fatalf("unexpected meta %+v", meta)
	}

	res, err := run(t, script, Context{Flag: "b"})
	if err != nil || !res.Correct || res.Part != "b" {
		t.Fatalf("expected part b, got %+v err=%v", res, err)
	}
	res, err = run(t, script, Context{Flag: "no"})
	if err != nil || res.Correct || res.Part != "" {
		t.Fatalf("expected WA, got %+v err=%v", res, err)
	}
	for _, flag := range []string{"t", "x"} {
		if _, err := run(t, script, Context{Flag: flag}); !errors.Is(err, ErrInvalidPartID) {
			t.Fatalf("flag %s: expected ErrInvalidPartID, got %v", flag, err)
		}
	}

	if meta, err := Inspect(`function judge(ctx) { return true; }`); err != nil || len(meta.Parts) != 0 {
		t.Fatalf("plain script: meta=%+v err=%v", meta, err)
	}
}

func TestPartsMetaInvalid(t *testing.T) {
	bad := map[string]string{
		"ratio sum":     `const PARTS = [{ id: "a", ratio: 0.5 }]; function judge(ctx) { return false; }`,
		"duplicate id":  `const PARTS = [{ id: "a", ratio: 0.5 }, { id: "a", ratio: 0.5 }]; function judge(ctx) { return false; }`,
		"empty id":      `const PARTS = [{ id: "", ratio: 1 }]; function judge(ctx) { return false; }`,
		"empty parts":   `const PARTS = []; function judge(ctx) { return false; }`,
		"not array":     `const PARTS = "a"; function judge(ctx) { return false; }`,
		"bad ratio":     `const PARTS = [{ id: "a", ratio: "1" }]; function judge(ctx) { return false; }`,
		"bad decay":     `const PARTS = [{ id: "a", ratio: 1 }]; const DECAY = "x"; function judge(ctx) { return false; }`,
		"bad blood":     `const PARTS = [{ id: "a", ratio: 1 }]; const BLOOD = 1; function judge(ctx) { return false; }`,
		"decay no part": `const DECAY = "part"; function judge(ctx) { return false; }`,
	}
	for name, script := range bad {
		if _, err := Inspect(script); err == nil {
			t.Errorf("%s: expected error", name)
		}
	}
}
