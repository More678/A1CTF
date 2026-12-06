package judgescriptstore

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"a1ctf/src/db/models"
)

const partScript = `const FLAG = "flag{[team_hash]}"
const PARTS = [
  { id: "a", name: "A", ratio: 0.4 },
  { id: "b", name: "B", ratio: 0.6 },
]
const DECAY = "part"
function judge(ctx) { return ctx.flag === "a" ? "a" : false }
`

// writeScript 不经过数据库把脚本写到临时目录，模拟 Save 之后的状态
func writeScript(t *testing.T, script string) string {
	t.Helper()
	Dir = t.TempDir()
	id := FileID(script)
	if err := os.WriteFile(filepath.Join(Dir, id), []byte(script), 0644); err != nil {
		t.Fatal(err)
	}
	return id
}

func TestStoredConfigOnlyKeepsFileID(t *testing.T) {
	id := writeScript(t, partScript)
	script := partScript
	tpl := "flag{old}"
	cfg := models.JudgeConfig{
		JudgeType:    models.JudgeTypeScript,
		JudgeScript:  &script,
		ScriptFileID: id,
		FlagTemplate: &tpl,
		Parts:        []models.JudgePart{{ID: "a", Ratio: 1}},
		DecayMode:    "part",
	}
	v, err := cfg.Value()
	if err != nil {
		t.Fatal(err)
	}
	var stored map[string]any
	if err := json.Unmarshal(v.([]byte), &stored); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"judge_script", "parts", "decay_mode", "blood_mode", "flag_template"} {
		if _, ok := stored[key]; ok {
			t.Errorf("stored config should not contain %q: %s", key, v)
		}
	}
	if stored["script_file_id"] != id {
		t.Errorf("script_file_id = %v, want %s", stored["script_file_id"], id)
	}

	var loaded models.JudgeConfig
	if err := loaded.Scan(v); err != nil {
		t.Fatal(err)
	}
	if loaded.JudgeScript == nil || *loaded.JudgeScript != partScript {
		t.Fatalf("script not loaded from file")
	}
	if len(loaded.Parts) != 2 || loaded.DecayMode != "part" || loaded.BloodMode != "whole" {
		t.Errorf("parts/decay/blood not read from script: %+v %q %q", loaded.Parts, loaded.DecayMode, loaded.BloodMode)
	}
	if loaded.FlagTemplate == nil || *loaded.FlagTemplate != "flag{[team_hash]}" {
		t.Errorf("flag template not read from script: %v", loaded.FlagTemplate)
	}
}

func TestStoredConfigKeepsInlineScriptWhenFileDiffers(t *testing.T) {
	id := writeScript(t, partScript)
	edited := partScript + "\n// edited\n"
	cfg := models.JudgeConfig{JudgeType: models.JudgeTypeScript, JudgeScript: &edited, ScriptFileID: id}
	v, err := cfg.Value()
	if err != nil {
		t.Fatal(err)
	}
	var stored map[string]any
	_ = json.Unmarshal(v.([]byte), &stored)
	if stored["judge_script"] != edited || stored["script_file_id"] != nil {
		t.Errorf("edited script should be stored inline until moved to a file: %s", v)
	}
}

func TestNonScriptConfigDropsScript(t *testing.T) {
	script := partScript
	tpl := "flag{[uuid]}"
	cfg := models.JudgeConfig{JudgeType: models.JudgeTypeDynamic, JudgeScript: &script, ScriptFileID: "x", FlagTemplate: &tpl}
	v, err := cfg.Value()
	if err != nil {
		t.Fatal(err)
	}
	var stored map[string]any
	_ = json.Unmarshal(v.([]byte), &stored)
	if _, ok := stored["judge_script"]; ok {
		t.Errorf("dynamic config should not store a script: %s", v)
	}
	if _, ok := stored["script_file_id"]; ok {
		t.Errorf("dynamic config should not store a script file: %s", v)
	}
	if stored["flag_template"] != tpl {
		t.Errorf("flag template lost: %s", v)
	}
}

func TestFileIDDependsOnContent(t *testing.T) {
	if FileID("a") != FileID("a") || FileID("a") == FileID("b") {
		t.Error("file id must be derived from content")
	}
}
