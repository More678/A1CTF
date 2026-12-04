package challengepack

import (
	"bytes"
	"errors"
	"io"
	"io/fs"
	"path"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"

	"a1ctf/src/db/models"
	"a1ctf/src/utils/slug"
)

// MaxTextFileSize YAML、Markdown、脚本等文本文件的大小上限
const MaxTextFileSize = 16 << 20

var yamlTypeSuffix = regexp.MustCompile(` in type [\w.\[\]*]+`)

// Root 找到包的根目录：根下直接有 challenges/ 或 game/；也接受外面多包一层文件夹的压缩包
func Root(fsys fs.FS) (fs.FS, error) {
	if isPackRoot(fsys) {
		return fsys, nil
	}
	entries, err := fs.ReadDir(fsys, ".")
	if err != nil {
		return nil, err
	}
	var dirs []string
	for _, e := range entries {
		// 忽略 macOS 压缩时附带的目录
		if e.IsDir() && e.Name() != "__MACOSX" {
			dirs = append(dirs, e.Name())
		}
	}
	if len(dirs) == 1 {
		sub, err := fs.Sub(fsys, dirs[0])
		if err == nil && isPackRoot(sub) {
			return sub, nil
		}
	}
	return nil, errorf(".", "no challenges/ or game/ directory found")
}

func isPackRoot(fsys fs.FS) bool {
	for _, d := range []string{ChallengesDir, GameDir} {
		if st, err := fs.Stat(fsys, d); err == nil && st.IsDir() {
			return true
		}
	}
	return false
}

func readText(fsys fs.FS, name string, required bool) (string, error) {
	f, err := fsys.Open(name)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) && !required {
			return "", nil
		}
		if errors.Is(err, fs.ErrNotExist) {
			return "", errorf(name, "file is missing")
		}
		return "", errorf(name, "%v", err)
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, MaxTextFileSize+1))
	if err != nil {
		return "", errorf(name, "%v", err)
	}
	if len(b) > MaxTextFileSize {
		return "", errorf(name, "file is too large")
	}
	return string(b), nil
}

// readYAML 严格解析：出现不认识的字段时报错
func readYAML(fsys fs.FS, name string, required bool, v any) (bool, error) {
	text, err := readText(fsys, name, required)
	if err != nil {
		return false, err
	}
	if text == "" {
		if required {
			return false, errorf(name, "file is empty")
		}
		return false, nil
	}
	dec := yaml.NewDecoder(bytes.NewReader([]byte(text)))
	dec.KnownFields(true)
	if err := dec.Decode(v); err != nil && !errors.Is(err, io.EOF) {
		msg := strings.TrimPrefix(err.Error(), "yaml: ")
		msg = strings.TrimPrefix(msg, "unmarshal errors:\n")
		msg = yamlTypeSuffix.ReplaceAllString(strings.TrimSpace(msg), "")
		return false, errorf(name, "%s", msg)
	}
	return true, nil
}

func fileExists(fsys fs.FS, name string) bool {
	st, err := fs.Stat(fsys, name)
	return err == nil && !st.IsDir()
}

// cleanRel 校验包内相对路径，不允许跳出目录
func cleanRel(p string) (string, bool) {
	if p == "" || strings.Contains(p, `\`) || path.IsAbs(p) {
		return "", false
	}
	c := path.Clean(p)
	if c == "." || c == ".." || strings.HasPrefix(c, "../") {
		return "", false
	}
	return c, true
}

// Read 读取整个包并校验格式，文件内容（附件等）不读，只检查是否存在
func Read(fsys fs.FS) (*Pack, error) {
	p := &Pack{}
	configs, err := fs.Glob(fsys, ChallengesDir+"/*/*/"+ChallengeConfigName)
	if err != nil {
		return nil, err
	}
	sort.Strings(configs)
	seen := map[string]string{}
	for _, cfgPath := range configs {
		ch, err := readChallenge(fsys, path.Dir(cfgPath))
		if err != nil {
			return nil, err
		}
		if other, ok := seen[ch.Slug]; ok {
			return nil, errorf(ch.Dir(), "slug %q is also used by %s", ch.Slug, other)
		}
		seen[ch.Slug] = ch.Dir()
		p.Challenges = append(p.Challenges, ch)
	}
	if fileExists(fsys, GameConfigName) {
		g, err := readGame(fsys)
		if err != nil {
			return nil, err
		}
		p.Game = g
	}
	if len(p.Challenges) == 0 && p.Game == nil {
		return nil, errorf(ChallengesDir, "no challenge found (expected challenges/<category>/<slug>/challenge.yaml)")
	}
	return p, nil
}

func readChallenge(fsys fs.FS, dir string) (*Challenge, error) {
	ch := &Challenge{Slug: path.Base(dir), Category: path.Base(path.Dir(dir)), Files: map[string]string{}}
	if !slug.Valid(ch.Slug) {
		return nil, errorf(dir, "directory name %q is not a valid slug (lowercase letters, digits and hyphens, at most %d characters)", ch.Slug, slug.MaxLen)
	}
	cfgPath := dir + "/" + ChallengeConfigName
	if _, err := readYAML(fsys, cfgPath, true, &ch.Config); err != nil {
		return nil, err
	}
	cfg := &ch.Config
	if strings.TrimSpace(cfg.Name) == "" {
		return nil, errorf(cfgPath, "name is required")
	}
	if _, ok := parseCategory(cfg.Category); !ok {
		return nil, errorf(cfgPath, "category %q is invalid", cfg.Category)
	}
	if _, ok := lookup(flagTypes, cfg.FlagType); !ok {
		return nil, errorf(cfgPath, "flag_type must be one of: %s", names(flagTypes))
	}
	jt, ok := lookup(judgeTypes, cfg.Judge.Type)
	if !ok {
		return nil, errorf(cfgPath, "judge.type must be one of: %s", names(judgeTypes))
	}

	var err error
	if ch.Description, err = readText(fsys, dir+"/"+DescriptionName, false); err != nil {
		return nil, err
	}
	scriptPath := dir + "/" + JudgeScriptName
	if jt == models.JudgeTypeScript {
		if ch.Script, err = readText(fsys, scriptPath, true); err != nil {
			return nil, err
		}
	} else if fileExists(fsys, scriptPath) {
		return nil, errorf(scriptPath, "judge.type is not script, remove this file or set judge.type to script")
	}

	hasPool := false
	for i, a := range cfg.Attachments {
		field := func(name string) string { return "attachments[" + strconv.Itoa(i) + "]." + name }
		if strings.TrimSpace(a.Name) == "" {
			return nil, errorf(cfgPath, "%s is required", field("name"))
		}
		at, ok := lookup(attachmentTypes, a.Type)
		if !ok {
			return nil, errorf(cfgPath, "%s must be one of: %s", field("type"), names(attachmentTypes))
		}
		switch at {
		case models.AttachmentTypeStaticFile:
			rel, ok := cleanRel(a.File)
			if !ok {
				return nil, errorf(cfgPath, "%s must be a path inside the challenge directory", field("file"))
			}
			full := dir + "/" + rel
			if !fileExists(fsys, full) {
				return nil, errorf(full, "file is missing (referenced by %s)", field("file"))
			}
			cfg.Attachments[i].File = rel
			ch.Files[rel] = full
		case models.AttachmentTypeRemoteFile:
			if a.URL == "" {
				return nil, errorf(cfgPath, "%s is required", field("url"))
			}
		case models.AttachmentTypeAttachmentPool:
			if hasPool {
				return nil, errorf(cfgPath, "%s: only one pool attachment is allowed", field("type"))
			}
			hasPool = true
		}
	}

	poolPath := dir + "/" + PoolConfigName
	if fileExists(fsys, poolPath) {
		if !hasPool {
			return nil, errorf(poolPath, "there is no attachment with type pool in %s", ChallengeConfigName)
		}
		if _, err := readYAML(fsys, poolPath, true, &ch.Pool); err != nil {
			return nil, err
		}
		for i, e := range ch.Pool {
			if strings.TrimSpace(e.Flag) == "" {
				return nil, errorf(poolPath, "[%d].flag is required", i)
			}
			if e.File == "" || strings.ContainsAny(e.File, `/\`) || e.File == "." || e.File == ".." {
				return nil, errorf(poolPath, "[%d].file must be a file name in %s/", i, PoolFilesDir)
			}
			rel := PoolFilesDir + "/" + e.File
			full := dir + "/" + rel
			if !fileExists(fsys, full) {
				return nil, errorf(full, "file is missing (referenced by [%d].file)", i)
			}
			ch.Files[rel] = full
		}
	}
	return ch, nil
}

func readGame(fsys fs.FS) (*Game, error) {
	g := &Game{Scripts: map[string]string{}, Files: map[string]string{}}
	if _, err := readYAML(fsys, GameConfigName, true, &g.Config); err != nil {
		return nil, err
	}
	cfg := &g.Config
	if strings.TrimSpace(cfg.Name) == "" {
		return nil, errorf(GameConfigName, "name is required")
	}
	if _, ok := lookup(teamPolicies, cfg.TeamPolicy); !ok {
		return nil, errorf(GameConfigName, "team_policy must be one of: %s", names(teamPolicies))
	}
	if cfg.StartTime.IsZero() || cfg.EndTime.IsZero() || !cfg.EndTime.After(cfg.StartTime) {
		return nil, errorf(GameConfigName, "start_time and end_time are required and end_time must be after start_time")
	}
	stages := map[string]bool{}
	for i, s := range cfg.Stages {
		if s.Name == "" {
			return nil, errorf(GameConfigName, "stages[%d].name is required", i)
		}
		stages[s.Name] = true
	}
	for i, gr := range cfg.Groups {
		if strings.TrimSpace(gr.Name) == "" {
			return nil, errorf(GameConfigName, "groups[%d].name is required", i)
		}
	}
	for _, a := range []struct {
		field string
		value *string
	}{{"poster", &cfg.Poster}, {"icon_light", &cfg.IconLight}, {"icon_dark", &cfg.IconDark}} {
		v := *a.value
		if v == "" || strings.Contains(v, "://") || strings.HasPrefix(v, "/") {
			continue // 外部地址原样保留
		}
		rel, ok := cleanRel(v)
		full := GameDir + "/" + rel
		if !ok || !fileExists(fsys, full) {
			return nil, errorf(GameConfigName, "%s: file %s is missing", a.field, full)
		}
		*a.value = rel
		g.Files[rel] = full
	}

	var err error
	if g.Description, err = readText(fsys, GameDescriptionName, false); err != nil {
		return nil, err
	}
	if _, err := readYAML(fsys, GameChallengesName, false, &g.Challenges); err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	for i, gc := range g.Challenges {
		if gc.Slug == "" {
			return nil, errorf(GameChallengesName, "[%d].slug is required", i)
		}
		if seen[gc.Slug] {
			return nil, errorf(GameChallengesName, "[%d].slug %q appears more than once", i, gc.Slug)
		}
		seen[gc.Slug] = true
		if gc.Stage != "" && !stages[gc.Stage] {
			return nil, errorf(GameChallengesName, "[%d].stage %q is not defined in %s", i, gc.Stage, GameConfigName)
		}
		scriptPath := GameJudgeDir + "/" + gc.Slug + ".js"
		if gc.Judge == nil {
			if fileExists(fsys, scriptPath) {
				return nil, errorf(scriptPath, "[%d] has no judge override, remove this file or add judge to %s", i, GameChallengesName)
			}
			continue
		}
		jt, ok := lookup(judgeTypes, gc.Judge.Type)
		if !ok {
			return nil, errorf(GameChallengesName, "[%d].judge.type must be one of: %s", i, names(judgeTypes))
		}
		if jt == models.JudgeTypeScript {
			script, err := readText(fsys, scriptPath, true)
			if err != nil {
				return nil, err
			}
			g.Scripts[gc.Slug] = script
		}
	}
	if _, err := readYAML(fsys, GameNoticesName, false, &g.Notices); err != nil {
		return nil, err
	}
	for i, n := range g.Notices {
		if strings.TrimSpace(n.Title) == "" {
			return nil, errorf(GameNoticesName, "[%d].title is required", i)
		}
	}
	return g, nil
}
