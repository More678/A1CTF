// Package judgescript 实现评测模式中的「脚本匹配」：使用 goja 在进程内执行出题人编写的 JS 评测脚本。
//
// 脚本约定：
//
//	function judge(ctx) {
//	    return ctx.flag === ctx.team_flag;
//	}
//
// judge 必须返回布尔值，true 为 AC，false 为 WA；抛出异常、超时或返回非布尔值都视为评测错误。
package judgescript

import (
	"crypto/hmac"
	"crypto/md5"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/dop251/goja"
)

const (
	// MaxScriptSize 评测脚本最大长度（字节）
	MaxScriptSize = 64 * 1024
	// DefaultTimeout 单次评测脚本执行超时
	DefaultTimeout = time.Second
	// EntryFunctionName 脚本入口函数名
	EntryFunctionName = "judge"

	maxCallStackSize  = 1024
	maxLogLines       = 100
	maxLogLineLength  = 1024
	maxCachedPrograms = 512
)

var (
	ErrEmptyScript      = errors.New("judge script is empty")
	ErrScriptTooLarge   = fmt.Errorf("judge script exceeds %d bytes", MaxScriptSize)
	ErrMissingJudgeFunc = errors.New("judge script must define function judge(ctx)")
	ErrNonBooleanResult = errors.New("judge(ctx) must return a boolean")
	ErrTimeout          = errors.New("judge script timed out")
)

// Context 传给脚本 judge(ctx) 的参数
type Context struct {
	Flag         string `json:"flag"`
	TeamFlag     string `json:"team_flag"`
	FlagTemplate string `json:"flag_template"`
	PoolFlag     string `json:"pool_flag"`
	TeamID       int64  `json:"team_id"`
	TeamName     string `json:"team_name"`
	TeamHash     string `json:"team_hash"`
	GameID       int64  `json:"game_id"`
	ChallengeID  int64  `json:"challenge_id"`
	SubmitterID  string `json:"submitter_id"`
}

func (c Context) toJSObject() map[string]interface{} {
	return map[string]interface{}{
		"flag":          c.Flag,
		"team_flag":     c.TeamFlag,
		"flag_template": c.FlagTemplate,
		"pool_flag":     c.PoolFlag,
		"team_id":       c.TeamID,
		"team_name":     c.TeamName,
		"team_hash":     c.TeamHash,
		"game_id":       c.GameID,
		"challenge_id":  c.ChallengeID,
		"submitter_id":  c.SubmitterID,
	}
}

// Result 脚本执行结果
type Result struct {
	Correct  bool
	Logs     []string
	Duration time.Duration
}

// programCache 以脚本内容为 key 缓存编译结果，容量满时整体清空（脚本数量很少，足够用）
var (
	programCache   = make(map[string]*goja.Program)
	programCacheMu sync.RWMutex
)

func compile(script string) (*goja.Program, error) {
	if strings.TrimSpace(script) == "" {
		return nil, ErrEmptyScript
	}
	if len(script) > MaxScriptSize {
		return nil, ErrScriptTooLarge
	}

	programCacheMu.RLock()
	program, ok := programCache[script]
	programCacheMu.RUnlock()
	if ok {
		return program, nil
	}

	program, err := goja.Compile("judge.js", script, true)
	if err != nil {
		return nil, err
	}

	programCacheMu.Lock()
	if len(programCache) >= maxCachedPrograms {
		programCache = make(map[string]*goja.Program)
	}
	programCache[script] = program
	programCacheMu.Unlock()

	return program, nil
}

// Validate 校验脚本：长度、语法，以及是否定义了 judge 函数。保存题目时调用。
func Validate(script string) error {
	program, err := compile(script)
	if err != nil {
		return err
	}

	vm, _ := newRuntime()
	_, err = runWithTimeout(vm, DefaultTimeout, func() (goja.Value, error) {
		if _, err := vm.RunProgram(program); err != nil {
			return nil, err
		}
		if _, ok := goja.AssertFunction(vm.Get(EntryFunctionName)); !ok {
			return nil, ErrMissingJudgeFunc
		}
		return nil, nil
	})
	return err
}

// Run 执行评测脚本
func Run(script string, ctx Context, timeout time.Duration) (Result, error) {
	start := time.Now()
	result := Result{}

	program, err := compile(script)
	if err != nil {
		return result, err
	}

	vm, logs := newRuntime()
	value, err := runWithTimeout(vm, timeout, func() (goja.Value, error) {
		if _, err := vm.RunProgram(program); err != nil {
			return nil, err
		}
		judgeFunc, ok := goja.AssertFunction(vm.Get(EntryFunctionName))
		if !ok {
			return nil, ErrMissingJudgeFunc
		}
		return judgeFunc(goja.Undefined(), vm.ToValue(ctx.toJSObject()))
	})

	result.Duration = time.Since(start)
	result.Logs = *logs
	if err != nil {
		return result, err
	}

	correct, ok := value.Export().(bool)
	if !ok {
		return result, ErrNonBooleanResult
	}
	result.Correct = correct
	return result, nil
}

func runWithTimeout(vm *goja.Runtime, timeout time.Duration, fn func() (goja.Value, error)) (value goja.Value, err error) {
	if timeout <= 0 {
		timeout = DefaultTimeout
	}
	timer := time.AfterFunc(timeout, func() {
		vm.Interrupt(ErrTimeout)
	})
	defer timer.Stop()

	defer func() {
		// goja 在极端情况下（如栈溢出）可能 panic，统一转成错误
		if r := recover(); r != nil {
			value = nil
			err = fmt.Errorf("judge script panicked: %v", r)
		}
	}()

	value, err = fn()
	if err != nil {
		var interrupted *goja.InterruptedError
		if errors.As(err, &interrupted) {
			return nil, ErrTimeout
		}
	}
	return value, err
}

func newRuntime() (*goja.Runtime, *[]string) {
	vm := goja.New()
	vm.SetMaxCallStackSize(maxCallStackSize)

	logs := make([]string, 0)
	logFunc := func(call goja.FunctionCall) goja.Value {
		if len(logs) >= maxLogLines {
			return goja.Undefined()
		}
		parts := make([]string, 0, len(call.Arguments))
		for _, arg := range call.Arguments {
			parts = append(parts, arg.String())
		}
		line := strings.Join(parts, " ")
		if len(line) > maxLogLineLength {
			line = line[:maxLogLineLength] + "..."
		}
		logs = append(logs, line)
		return goja.Undefined()
	}

	console := vm.NewObject()
	_ = console.Set("log", logFunc)
	_ = console.Set("info", logFunc)
	_ = console.Set("warn", logFunc)
	_ = console.Set("error", logFunc)
	_ = vm.Set("console", console)

	_ = vm.Set("utils", newUtils(vm))

	return vm, &logs
}

func newUtils(vm *goja.Runtime) *goja.Object {
	utils := vm.NewObject()

	_ = utils.Set("md5", func(s string) string {
		sum := md5.Sum([]byte(s))
		return hex.EncodeToString(sum[:])
	})
	_ = utils.Set("sha1", func(s string) string {
		sum := sha1.Sum([]byte(s))
		return hex.EncodeToString(sum[:])
	})
	_ = utils.Set("sha256", func(s string) string {
		sum := sha256.Sum256([]byte(s))
		return hex.EncodeToString(sum[:])
	})
	_ = utils.Set("hmac_sha256", func(key string, s string) string {
		mac := hmac.New(sha256.New, []byte(key))
		mac.Write([]byte(s))
		return hex.EncodeToString(mac.Sum(nil))
	})
	_ = utils.Set("base64_encode", func(s string) string {
		return base64.StdEncoding.EncodeToString([]byte(s))
	})
	_ = utils.Set("base64_decode", func(s string) string {
		b, err := base64.StdEncoding.DecodeString(s)
		if err != nil {
			panic(vm.NewTypeError("base64_decode: %v", err))
		}
		return string(b)
	})
	_ = utils.Set("hex_encode", func(s string) string {
		return hex.EncodeToString([]byte(s))
	})
	_ = utils.Set("hex_decode", func(s string) string {
		b, err := hex.DecodeString(s)
		if err != nil {
			panic(vm.NewTypeError("hex_decode: %v", err))
		}
		return string(b)
	})

	return utils
}
