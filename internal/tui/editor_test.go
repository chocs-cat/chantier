package tui

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// standIn puts an editor called name in the folder, which notes its arguments
// and then runs the script. It returns the path of the notes.
func standIn(t *testing.T, folder, name, script string) string {
	t.Helper()
	path := filepath.Join(folder, name)
	content := "#!/bin/sh\nprintf '%s\\0' \"$@\" >\"$0.log\"\n" + script + "\n"
	if err := os.WriteFile(path, []byte(content), 0o755); err != nil {
		t.Fatal(err)
	}
	return path + ".log"
}

// checkArgs checks the arguments a stand-in was last run with.
func checkArgs(t *testing.T, log string, want ...string) {
	t.Helper()
	content, err := os.ReadFile(log)
	if err != nil {
		t.Errorf("the editor didn't run: %v", err)
		return
	}
	got := strings.Split(strings.TrimSuffix(string(content), "\x00"), "\x00")
	if !slices.Equal(got, want) {
		t.Errorf("the editor got %q, want %q", got, want)
	}
}

func TestEditorCommand(t *testing.T) {
	folder := t.TempDir()
	logs := map[string]string{}
	for _, name := range []string{"visual", "editor", "vi"} {
		logs[name] = standIn(t, folder, name, "")
	}
	spaced := standIn(t, filepath.Join(folder), "my editor", "")
	t.Setenv("PATH", folder)

	plain := "/tmp/AGENTS.md"
	tests := []struct {
		name, visual, editor, path string
		log                        string
		want                       []string
	}{
		{"VISUAL first", "visual", "editor", plain, logs["visual"], []string{plain}},
		{"then EDITOR", "", "editor", plain, logs["editor"], []string{plain}},
		{"then vi", "", "", plain, logs["vi"], []string{plain}},
		{"blank ones", " ", "\n", plain, logs["vi"], []string{plain}},
		{"arguments", `visual --wait "two words"`, "", plain, logs["visual"], []string{"--wait", "two words", plain}},
		{"a quoted command", `"my editor" -n`, "", plain, spaced, []string{"-n", plain}},
		{"a hard path", "visual", "", `/tmp/it's "$HOME" *;  x`, logs["visual"], []string{`/tmp/it's "$HOME" *;  x`}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Setenv("VISUAL", test.visual)
			t.Setenv("EDITOR", test.editor)
			for _, log := range append([]string{spaced}, logs["visual"], logs["editor"], logs["vi"]) {
				_ = os.Remove(log)
			}
			if output, err := editorCommand(test.path).CombinedOutput(); err != nil {
				t.Fatalf("the editor failed: %v: %s", err, output)
			}
			checkArgs(t, test.log, test.want...)
		})
	}
}
