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
	}
	cases := map[string][]tc{
		"static": {
			{Context{Flag: " FLAG{Abc} ", FlagTemplate: "flag{abc}"}, true},
			{Context{Flag: "flag{abc}", TeamFlag: "flag{team}", FlagTemplate: "flag{abc}"}, false},
			{Context{Flag: "flag{TEAM}", TeamFlag: "flag{team}", FlagTemplate: "flag{abc}"}, true},
		},
		"attachment_pool": {
			{Context{Flag: "flag{p1} ", PoolFlag: "flag{p1}"}, true},
			{Context{Flag: "flag{p2}", PoolFlag: "flag{p1}"}, false},
			{Context{Flag: "", PoolFlag: ""}, false},
		},
		"hmac_team": {
			{Context{Flag: hmacFlag("hash-a"), TeamHash: "hash-a"}, true},
			{Context{Flag: hmacFlag("hash-b"), TeamHash: "hash-a"}, false},
		},
		"numeric_tolerance": {
			{Context{Flag: "flag{3.1416}"}, true},
			{Context{Flag: "3.14159"}, true},
			{Context{Flag: "flag{3.2}"}, false},
			{Context{Flag: "flag{pi}"}, false},
		},
		"hash": {
			{Context{Flag: "flag{example}"}, true},
			{Context{Flag: "flag{wrong}"}, false},
		},
		"regex": {
			{Context{Flag: "flag{0123456789abcdef0123456789abcdef}"}, true},
			{Context{Flag: "flag{xyz}"}, false},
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
