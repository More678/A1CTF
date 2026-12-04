// Package judgescript 实现评测模式中的「脚本匹配」：使用 goja 在进程内执行出题人编写的 JS 评测脚本。
//
// 脚本约定：
//
//	function judge(ctx) {
//	    return ctx.flag === ctx.team_flag;
//	}
//
// judge 必须返回布尔值，true 为 AC，false 为 WA；抛出异常、超时或返回非布尔值都视为评测错误。
//
// 分段得分：脚本顶层声明 PARTS 常量后，judge 改为返回命中的分段 id（字符串）或 false。
//
//	const PARTS = [
//	    { id: "p1", name: "第一段", ratio: 0.3 },
//	    { id: "p2", name: "第二段", ratio: 0.7, flag: "flag{p2_[team_hash]}" },
//	];
//	const DECAY = "whole"; // whole: 按完整解出的队伍数衰减；part: 各段按自己的解出数单独衰减
//	const BLOOD = "whole"; // whole: 最先交全所有分段的队伍得血分；part: 每段单独计算一二三血
//
// 脚本也可以声明题目的 Flag 类型和 flag 模板，声明后题目表单里不再需要单独设置：
//
//	const FLAG_TYPE = "dynamic"; // dynamic / static / attachment_pool
//	const FLAG = "flag{[team_hash]}"; // 即 ctx.flag_template，动态 Flag 按它为每队生成 flag
//
// FLAG 和 PARTS[].flag 是 flag 模板，支持 [team_hash]、[team_name]、[game_id]、[uuid]、[random_string_??]。
// 其他字符串可以用 utils.render_flag(s) 按当前队伍替换 [team_hash]、[team_name]、[game_id]。
//
// 分段可选 flag 字段：动态 Flag 题目会按它为每支队伍单独生成该段的 flag，注入容器环境变量
// A1CTF_FLAG_<ID>（见 PartFlagEnvName），脚本里通过 ctx.part_flags[id] 读取。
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
	"math"
	"regexp"
	"sort"
	"strconv"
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

	// MaxParts 分段数量上限
	MaxParts = 20

	// ModeWhole 按完整解出（交全所有分段）计算
	ModeWhole = "whole"
	// ModePart 每个分段单独计算
	ModePart = "part"

	// FLAG_TYPE 常量的取值
	FlagTypeDynamic        = "dynamic"
	FlagTypeStatic         = "static"
	FlagTypeAttachmentPool = "attachment_pool"
)

var (
	ErrEmptyScript      = errors.New("judge script is empty")
	ErrScriptTooLarge   = fmt.Errorf("judge script exceeds %d bytes", MaxScriptSize)
	ErrMissingJudgeFunc = errors.New("judge script must define function judge(ctx)")
	ErrNonBooleanResult = errors.New("judge(ctx) must return a boolean")
	ErrTimeout          = errors.New("judge script timed out")
	ErrInvalidPartID    = errors.New("judge(ctx) must return false or the id of a part declared in PARTS")
)

// Part 脚本 PARTS 常量中声明的一个分段
type Part struct {
	ID    string  `json:"id"`
	Name  string  `json:"name"`
	Ratio float64 `json:"ratio"`
	// Flag 该段的动态 flag 模板，为空表示该段 flag 由脚本自行判定
	Flag string `json:"flag,omitempty"`
}

// Meta 从脚本顶层常量读出的分段配置。Parts 为空表示普通题目（judge 返回布尔值）。
type Meta struct {
	Parts     []Part `json:"parts,omitempty"`
	DecayMode string `json:"decay_mode,omitempty"`
	BloodMode string `json:"blood_mode,omitempty"`
	// FlagType 脚本 FLAG_TYPE 常量声明的 Flag 类型，为空表示沿用题目设置
	FlagType string `json:"flag_type,omitempty"`
	// Flag 脚本 FLAG 常量声明的 flag 模板，为空表示沿用题目设置
	Flag string `json:"flag,omitempty"`
}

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
	// PartFlags 本队各分段的动态 flag（分段 id -> flag）
	PartFlags map[string]string `json:"part_flags"`
}

func (c Context) toJSObject() map[string]interface{} {
	partFlags := make(map[string]interface{}, len(c.PartFlags))
	for k, v := range c.PartFlags {
		partFlags[k] = v
	}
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
		"part_flags":    partFlags,
	}
}

// Result 脚本执行结果
type Result struct {
	Correct bool
	// Part 分段题目命中的分段 id，普通题目为空
	Part string
	// Meta 脚本声明的分段配置
	Meta     Meta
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

// Validate 校验脚本：长度、语法、是否定义了 judge 函数，以及分段常量是否合法。保存题目时调用。
func Validate(script string) error {
	_, err := Inspect(script)
	return err
}

// Inspect 校验脚本并读出 PARTS / DECAY / BLOOD 常量
func Inspect(script string) (Meta, error) {
	program, err := compile(script)
	if err != nil {
		return Meta{}, err
	}

	vm, _ := newRuntime(Context{})
	var meta Meta
	_, err = runWithTimeout(vm, DefaultTimeout, func() (goja.Value, error) {
		if _, err := vm.RunProgram(program); err != nil {
			return nil, err
		}
		if _, ok := goja.AssertFunction(vm.Get(EntryFunctionName)); !ok {
			return nil, ErrMissingJudgeFunc
		}
		var err error
		meta, err = readMeta(vm)
		return nil, err
	})
	return meta, err
}

// readMeta 读取并校验脚本顶层的 PARTS / DECAY / BLOOD / FLAG_TYPE / FLAG 常量（需在 RunProgram 之后调用）
func readMeta(vm *goja.Runtime) (Meta, error) {
	readGlobal := func(name string) (goja.Value, error) {
		return vm.RunString("typeof " + name + " === 'undefined' ? undefined : " + name)
	}

	flagType, flag, err := readFlagMeta(readGlobal)
	if err != nil {
		return Meta{}, err
	}
	meta, err := readPartsMeta(readGlobal)
	meta.FlagType = flagType
	meta.Flag = flag
	if err != nil {
		return meta, err
	}
	if meta.HasPartFlags() && flagType != "" && flagType != FlagTypeDynamic {
		return meta, fmt.Errorf("part flag templates in PARTS require FLAG_TYPE = \"%s\"", FlagTypeDynamic)
	}
	return meta, nil
}

// readFlagMeta 读取 FLAG_TYPE / FLAG 常量
func readFlagMeta(readGlobal func(string) (goja.Value, error)) (string, string, error) {
	flagTypeValue, err := readGlobal("FLAG_TYPE")
	if err != nil {
		return "", "", err
	}
	flagValue, err := readGlobal("FLAG")
	if err != nil {
		return "", "", err
	}

	flagType := ""
	if !goja.IsUndefined(flagTypeValue) {
		str, ok := flagTypeValue.Export().(string)
		if !ok || (str != FlagTypeDynamic && str != FlagTypeStatic && str != FlagTypeAttachmentPool) {
			return "", "", fmt.Errorf("FLAG_TYPE must be \"%s\", \"%s\" or \"%s\"", FlagTypeDynamic, FlagTypeStatic, FlagTypeAttachmentPool)
		}
		flagType = str
	}

	flag := ""
	if !goja.IsUndefined(flagValue) {
		str, ok := flagValue.Export().(string)
		if !ok || len(strings.TrimSpace(str)) < 4 {
			return "", "", errors.New("FLAG must be a flag template of at least 4 characters")
		}
		if flagType == FlagTypeAttachmentPool {
			return "", "", errors.New("FLAG cannot be used with FLAG_TYPE = \"attachment_pool\": the flags come from the attachment pool")
		}
		flag = str
	}
	return flagType, flag, nil
}

// readPartsMeta 读取并校验 PARTS / DECAY / BLOOD 常量
func readPartsMeta(readGlobal func(string) (goja.Value, error)) (Meta, error) {
	meta := Meta{}

	partsValue, err := readGlobal("PARTS")
	if err != nil {
		return meta, err
	}
	decayValue, err := readGlobal("DECAY")
	if err != nil {
		return meta, err
	}
	bloodValue, err := readGlobal("BLOOD")
	if err != nil {
		return meta, err
	}

	if goja.IsUndefined(partsValue) || goja.IsNull(partsValue) {
		if !goja.IsUndefined(decayValue) || !goja.IsUndefined(bloodValue) {
			return meta, errors.New("DECAY / BLOOD only take effect together with PARTS")
		}
		return meta, nil
	}

	rawParts, ok := partsValue.Export().([]interface{})
	if !ok || len(rawParts) == 0 {
		return meta, errors.New("PARTS must be a non-empty array")
	}
	if len(rawParts) > MaxParts {
		return meta, fmt.Errorf("PARTS can declare at most %d parts", MaxParts)
	}

	seen := make(map[string]bool)
	seenEnv := make(map[string]string)
	total := 0.0
	for i, raw := range rawParts {
		obj, ok := raw.(map[string]interface{})
		if !ok {
			return meta, fmt.Errorf("PARTS[%d] must be an object like { id, name, ratio }", i)
		}
		id, _ := obj["id"].(string)
		name, _ := obj["name"].(string)
		ratio, ok := toFloat(obj["ratio"])
		if strings.TrimSpace(id) == "" {
			return meta, fmt.Errorf("PARTS[%d].id must be a non-empty string", i)
		}
		if seen[id] {
			return meta, fmt.Errorf("PARTS[%d].id %q is duplicated", i, id)
		}
		seen[id] = true
		env := PartFlagEnvName(id)
		if other, ok := seenEnv[env]; ok {
			return meta, fmt.Errorf("PARTS[%d].id %q and %q map to the same environment variable %s", i, id, other, env)
		}
		seenEnv[env] = id
		flagTemplate := ""
		if rawFlag, exists := obj["flag"]; exists && rawFlag != nil {
			str, ok := rawFlag.(string)
			if !ok || len(strings.TrimSpace(str)) < 4 {
				return meta, fmt.Errorf("PARTS[%d].flag must be a flag template of at least 4 characters", i)
			}
			flagTemplate = str
		}
		if !ok || ratio <= 0 || ratio > 1 || math.IsNaN(ratio) {
			return meta, fmt.Errorf("PARTS[%d].ratio must be a number in (0, 1]", i)
		}
		if strings.TrimSpace(name) == "" {
			name = id
		}
		total += ratio
		meta.Parts = append(meta.Parts, Part{ID: id, Name: name, Ratio: ratio, Flag: flagTemplate})
	}
	if math.Abs(total-1) > 1e-6 {
		return meta, fmt.Errorf("the ratios in PARTS must add up to 1 (got %g)", total)
	}

	readMode := func(name string, value goja.Value) (string, error) {
		if goja.IsUndefined(value) {
			return ModeWhole, nil
		}
		mode, ok := value.Export().(string)
		if !ok || (mode != ModeWhole && mode != ModePart) {
			return "", fmt.Errorf("%s must be \"%s\" or \"%s\"", name, ModeWhole, ModePart)
		}
		return mode, nil
	}
	if meta.DecayMode, err = readMode("DECAY", decayValue); err != nil {
		return meta, err
	}
	if meta.BloodMode, err = readMode("BLOOD", bloodValue); err != nil {
		return meta, err
	}
	return meta, nil
}

// HasPartFlags 是否有分段声明了动态 flag 模板
func (m Meta) HasPartFlags() bool {
	for _, p := range m.Parts {
		if p.Flag != "" {
			return true
		}
	}
	return false
}

// PartFlagEnvName 分段 flag 注入容器时的环境变量名：A1CTF_FLAG_ 加大写的分段 id，
// 字母数字以外的字符替换成下划线
func PartFlagEnvName(partID string) string {
	var b strings.Builder
	b.WriteString("A1CTF_FLAG_")
	for _, r := range strings.ToUpper(partID) {
		if (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		} else {
			b.WriteByte('_')
		}
	}
	return b.String()
}

// PartFlagEnv 把分段 flag 转成容器环境变量（按分段 id 排序，保证顺序稳定）
func PartFlagEnv(partFlags map[string]string) [][2]string {
	ids := make([]string, 0, len(partFlags))
	for id := range partFlags {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	env := make([][2]string, 0, len(ids))
	for _, id := range ids {
		env = append(env, [2]string{PartFlagEnvName(id), partFlags[id]})
	}
	return env
}

func toFloat(v interface{}) (float64, bool) {
	switch n := v.(type) {
	case int64:
		return float64(n), true
	case float64:
		return n, true
	case int:
		return float64(n), true
	}
	return 0, false
}

// Run 执行评测脚本
func Run(script string, ctx Context, timeout time.Duration) (Result, error) {
	start := time.Now()
	result := Result{}

	program, err := compile(script)
	if err != nil {
		return result, err
	}

	vm, logs := newRuntime(ctx)
	var meta Meta
	value, err := runWithTimeout(vm, timeout, func() (goja.Value, error) {
		if _, err := vm.RunProgram(program); err != nil {
			return nil, err
		}
		judgeFunc, ok := goja.AssertFunction(vm.Get(EntryFunctionName))
		if !ok {
			return nil, ErrMissingJudgeFunc
		}
		var err error
		if meta, err = readMeta(vm); err != nil {
			return nil, err
		}
		return judgeFunc(goja.Undefined(), vm.ToValue(ctx.toJSObject()))
	})

	result.Duration = time.Since(start)
	result.Logs = *logs
	result.Meta = meta
	if err != nil {
		return result, err
	}

	exported := value.Export()

	// 普通题目：只接受布尔值
	if len(meta.Parts) == 0 {
		correct, ok := exported.(bool)
		if !ok {
			return result, ErrNonBooleanResult
		}
		result.Correct = correct
		return result, nil
	}

	// 分段题目：false 为 WA，字符串为命中的分段 id
	switch v := exported.(type) {
	case bool:
		if v {
			return result, ErrInvalidPartID
		}
		return result, nil
	case string:
		for _, part := range meta.Parts {
			if part.ID == v {
				result.Correct = true
				result.Part = v
				return result, nil
			}
		}
	}
	return result, ErrInvalidPartID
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

var randomTemplatePattern = regexp.MustCompile(`\[uuid\]|\[random_string_\d+\]`)

// RenderFlag 按本次评测的队伍替换 flag 模板中的 [team_hash]、[team_name]、[game_id]。
// [uuid]、[random_string_??] 每次生成都不同，只能写在 FLAG 和 PARTS[].flag 里由平台为每队生成，这里遇到会报错。
func RenderFlag(template string, ctx Context) (string, error) {
	if m := randomTemplatePattern.FindString(template); m != "" {
		return "", fmt.Errorf("%s is random, declare it in FLAG or PARTS[].flag and read ctx.team_flag / ctx.part_flags instead", m)
	}
	r := strings.NewReplacer(
		"[team_hash]", ctx.TeamHash,
		"[team_name]", ctx.TeamName,
		"[game_id]", strconv.FormatInt(ctx.GameID, 10),
	)
	return r.Replace(template), nil
}

func newRuntime(ctx Context) (*goja.Runtime, *[]string) {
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

	_ = vm.Set("utils", newUtils(vm, ctx))

	return vm, &logs
}

func newUtils(vm *goja.Runtime, ctx Context) *goja.Object {
	utils := vm.NewObject()

	_ = utils.Set("render_flag", func(template string) string {
		flag, err := RenderFlag(template, ctx)
		if err != nil {
			panic(vm.NewTypeError("render_flag: %v", err))
		}
		return flag
	})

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
