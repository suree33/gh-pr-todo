package initcmd

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Suree33/gh-pr-todo/internal/config"
	"github.com/Suree33/gh-pr-todo/internal/todotype"
	"github.com/spf13/pflag"
)

func TestCommandExecuteUsesTextFallback(t *testing.T) {
	userConfigDir := t.TempDir()
	var out bytes.Buffer
	var errOut bytes.Buffer
	usedText := false
	usedInteractive := false

	cmd := Command{
		In:            strings.NewReader("2\n"),
		Out:           &out,
		ErrOut:        &errOut,
		UsageOut:      &out,
		Getwd:         func() (string, error) { return t.TempDir(), nil },
		UserConfigDir: func() (string, error) { return userConfigDir, nil },
		chooser: chooser{
			useInteractive: func(in io.Reader, out io.Writer) bool { return false },
			interactive: func(in io.Reader, out io.Writer, repoPath string, repoErr error, globalPath string, globalErr error) (string, error) {
				usedInteractive = true
				return "", nil
			},
			text: func(in io.Reader, out io.Writer, repoPath string, repoErr error, globalPath string, globalErr error) (string, error) {
				usedText = true
				return globalPath, nil
			},
		},
	}

	if code := cmd.Execute(nil); code != 0 {
		t.Fatalf("Execute() exit code = %d, want 0 (stderr=%q)", code, errOut.String())
	}
	if !usedText {
		t.Fatal("Execute() did not use text fallback chooser")
	}
	if usedInteractive {
		t.Fatal("Execute() unexpectedly used interactive chooser")
	}
	wantPath := filepath.Join(userConfigDir, "gh-pr-todo", "config.yml")
	if _, err := os.Stat(wantPath); err != nil {
		t.Fatalf("expected file at %s: %v", wantPath, err)
	}
}

func TestCommandExecuteUsesInteractiveChooser(t *testing.T) {
	repoRoot := t.TempDir()
	if err := os.MkdirAll(filepath.Join(repoRoot, ".git"), 0755); err != nil {
		t.Fatalf("MkdirAll() error: %v", err)
	}

	var out bytes.Buffer
	var errOut bytes.Buffer
	usedText := false
	usedInteractive := false

	cmd := Command{
		In:            strings.NewReader("ignored"),
		Out:           &out,
		ErrOut:        &errOut,
		UsageOut:      &out,
		Getwd:         func() (string, error) { return repoRoot, nil },
		UserConfigDir: func() (string, error) { return t.TempDir(), nil },
		chooser: chooser{
			useInteractive: func(in io.Reader, out io.Writer) bool { return true },
			interactive: func(in io.Reader, out io.Writer, repoPath string, repoErr error, globalPath string, globalErr error) (string, error) {
				usedInteractive = true
				return repoPath, nil
			},
			text: func(in io.Reader, out io.Writer, repoPath string, repoErr error, globalPath string, globalErr error) (string, error) {
				usedText = true
				return "", nil
			},
		},
	}

	if code := cmd.Execute(nil); code != 0 {
		t.Fatalf("Execute() exit code = %d, want 0 (stderr=%q)", code, errOut.String())
	}
	if !usedInteractive {
		t.Fatal("Execute() did not use interactive chooser")
	}
	if usedText {
		t.Fatal("Execute() unexpectedly used text chooser")
	}
	wantPath := filepath.Join(repoRoot, ".gh-pr-todo.yml")
	if _, err := os.Stat(wantPath); err != nil {
		t.Fatalf("expected file at %s: %v", wantPath, err)
	}
}

func TestCommandExecuteRepoFlagWithForce(t *testing.T) {
	repoRoot := t.TempDir()
	if err := os.MkdirAll(filepath.Join(repoRoot, ".git"), 0755); err != nil {
		t.Fatalf("MkdirAll() error: %v", err)
	}
	configPath := filepath.Join(repoRoot, ".gh-pr-todo.yml")
	if err := os.WriteFile(configPath, []byte("original"), 0644); err != nil {
		t.Fatalf("WriteFile() error: %v", err)
	}

	var out bytes.Buffer
	var errOut bytes.Buffer
	cmd := Command{
		In:            strings.NewReader(""),
		Out:           &out,
		ErrOut:        &errOut,
		UsageOut:      &out,
		Getwd:         func() (string, error) { return repoRoot, nil },
		UserConfigDir: func() (string, error) { return t.TempDir(), nil },
	}

	if code := cmd.Execute([]string{"--repo", "--force"}); code != 0 {
		t.Fatalf("Execute() exit code = %d, want 0 (stderr=%q)", code, errOut.String())
	}

	data, err := os.ReadFile(configPath)
	if err != nil {
		t.Fatalf("ReadFile() error: %v", err)
	}
	cfg, err := config.Parse(data, configPath)
	if err != nil {
		t.Fatalf("Parse() error: %v", err)
	}
	if cfg.Severities["TODO"] != todotype.SeverityNotice {
		t.Fatalf("TODO severity = %v, want %v", cfg.Severities["TODO"], todotype.SeverityNotice)
	}
}

func TestCommandExecuteGlobalFlagSkipsGetwd(t *testing.T) {
	userConfigDir := t.TempDir()
	var out bytes.Buffer
	var errOut bytes.Buffer
	getwdCalled := false

	cmd := Command{
		In:       strings.NewReader(""),
		Out:      &out,
		ErrOut:   &errOut,
		UsageOut: &out,
		Getwd: func() (string, error) {
			getwdCalled = true
			return "", nil
		},
		UserConfigDir: func() (string, error) { return userConfigDir, nil },
	}

	if code := cmd.Execute([]string{"--global"}); code != 0 {
		t.Fatalf("Execute() exit code = %d, want 0 (stderr=%q)", code, errOut.String())
	}
	if getwdCalled {
		t.Fatal("Execute() called Getwd() for --global target")
	}
	wantPath := filepath.Join(userConfigDir, "gh-pr-todo", "config.yml")
	if _, err := os.Stat(wantPath); err != nil {
		t.Fatalf("expected file at %s: %v", wantPath, err)
	}
}

func TestCommandExecuteHelp(t *testing.T) {
	var out bytes.Buffer
	var errOut bytes.Buffer
	var usage bytes.Buffer
	cmd := Command{Out: &out, ErrOut: &errOut, UsageOut: &usage}

	if code := cmd.Execute([]string{"--help"}); code != 0 {
		t.Fatalf("Execute() exit code = %d, want 0", code)
	}
	if errOut.Len() != 0 {
		t.Fatalf("stderr = %q, want empty", errOut.String())
	}
	if out.Len() != 0 {
		t.Fatalf("stdout = %q, want empty", out.String())
	}
	if !strings.Contains(usage.String(), "gh pr-todo init [--repo | --global] [--force]") {
		t.Fatalf("usage = %q, expected init usage", usage.String())
	}
}

func TestCommandExecuteUnexpectedArgument(t *testing.T) {
	var out bytes.Buffer
	var errOut bytes.Buffer
	var usage bytes.Buffer
	cmd := Command{Out: &out, ErrOut: &errOut, UsageOut: &usage}

	if code := cmd.Execute([]string{"extra"}); code != 1 {
		t.Fatalf("Execute() exit code = %d, want 1", code)
	}
	if out.Len() != 0 {
		t.Fatalf("stdout = %q, want empty", out.String())
	}
	if usage.Len() != 0 {
		t.Fatalf("usageOut = %q, want empty", usage.String())
	}
	if !strings.Contains(errOut.String(), "gh pr-todo init: unexpected argument") {
		t.Fatalf("stderr = %q, expected unexpected argument error", errOut.String())
	}
	if !strings.Contains(errOut.String(), "gh pr-todo init [--repo | --global] [--force]") {
		t.Fatalf("stderr = %q, expected init usage on stderr", errOut.String())
	}
}

func TestShouldUseInteractivePromptReturnsFalseForDevNull(t *testing.T) {
	devNull, err := os.OpenFile(os.DevNull, os.O_RDWR, 0)
	if err != nil {
		t.Fatalf("OpenFile(%s) error: %v", os.DevNull, err)
	}
	t.Cleanup(func() {
		if err := devNull.Close(); err != nil {
			t.Errorf("Close(%s) error: %v", os.DevNull, err)
		}
	})

	if IsTerminalFile(devNull) {
		t.Fatalf("IsTerminalFile(%s) = true, want false", os.DevNull)
	}
	if ShouldUseInteractivePrompt(devNull, devNull) {
		t.Fatalf("ShouldUseInteractivePrompt(%s, %s) = true, want false", os.DevNull, os.DevNull)
	}
}

func TestPathOptions(t *testing.T) {
	t.Parallel()

	repoPath := filepath.Join("repo", ".gh-pr-todo.yml")
	globalPath := filepath.Join("config", "gh-pr-todo", "config.yml")

	t.Run("includes repo and global when both are available", func(t *testing.T) {
		t.Parallel()

		options := PathOptions(repoPath, nil, globalPath, nil)
		if len(options) != 2 {
			t.Fatalf("len(options) = %d, want 2", len(options))
		}
		if options[0].Key != "Project (.gh-pr-todo.yml)" {
			t.Fatalf("first option label = %q, want Project label", options[0].Key)
		}
		if options[0].Value != repoPath {
			t.Fatalf("first option = %q, want repo path %q", options[0].Value, repoPath)
		}
		wantGlobalLabel := "Global (" + globalPath + ")"
		if options[1].Key != wantGlobalLabel {
			t.Fatalf("second option label = %q, want %q", options[1].Key, wantGlobalLabel)
		}
		if options[1].Value != globalPath {
			t.Fatalf("second option = %q, want global path %q", options[1].Value, globalPath)
		}
	})

	t.Run("hides repo option outside git repo", func(t *testing.T) {
		t.Parallel()

		options := PathOptions(repoPath, errors.New("requires git repo"), globalPath, nil)
		if len(options) != 1 {
			t.Fatalf("len(options) = %d, want 1", len(options))
		}
		if options[0].Value != globalPath {
			t.Fatalf("only option = %q, want global path %q", options[0].Value, globalPath)
		}
	})
}

func TestChoosePathText(t *testing.T) {
	t.Parallel()

	repoPath := filepath.Join("repo", ".gh-pr-todo.yml")
	globalPath := filepath.Join("config", "gh-pr-todo", "config.yml")

	t.Run("available locations include scoped labels", func(t *testing.T) {
		t.Parallel()

		var buf bytes.Buffer
		got, err := ChoosePathText(strings.NewReader("1\n"), &buf, repoPath, nil, globalPath, nil)
		if err != nil {
			t.Fatalf("ChoosePathText() unexpected error: %v", err)
		}
		if got != repoPath {
			t.Fatalf("ChoosePathText() = %q, want %q", got, repoPath)
		}
		output := buf.String()
		if !strings.Contains(output, "1) Project (.gh-pr-todo.yml)") {
			t.Fatalf("output = %q, expected project label", output)
		}
		if !strings.Contains(output, "2) Global ("+globalPath+")") {
			t.Fatalf("output = %q, expected global label", output)
		}
	})

	t.Run("unavailable repo location includes scoped message", func(t *testing.T) {
		t.Parallel()

		var buf bytes.Buffer
		got, err := ChoosePathText(strings.NewReader("2\n"), &buf, repoPath, errors.New("not inside a Git repository"), globalPath, nil)
		if err != nil {
			t.Fatalf("ChoosePathText() unexpected error: %v", err)
		}
		if got != globalPath {
			t.Fatalf("ChoosePathText() = %q, want %q", got, globalPath)
		}
		if !strings.Contains(buf.String(), "1) Project (unavailable: not inside a Git repository)") {
			t.Fatalf("output = %q, expected unavailable project label", buf.String())
		}
	})

	t.Run("unavailable global location includes scoped message", func(t *testing.T) {
		t.Parallel()

		var buf bytes.Buffer
		_, err := ChoosePathText(strings.NewReader("1\n"), &buf, repoPath, nil, globalPath, errors.New("user config directory is empty"))
		if err != nil {
			t.Fatalf("ChoosePathText() unexpected error: %v", err)
		}
		if !strings.Contains(buf.String(), "2) Global (unavailable: user config directory not available)") {
			t.Fatalf("output = %q, expected unavailable global label", buf.String())
		}
	})

	t.Run("no available locations returns before prompting", func(t *testing.T) {
		t.Parallel()

		var buf bytes.Buffer
		_, err := ChoosePathText(strings.NewReader(""), &buf, repoPath, errors.New("not inside a Git repository"), "", errors.New("user config directory is empty"))
		if err == nil || !strings.Contains(err.Error(), "no config file location available") {
			t.Fatalf("ChoosePathText() error = %v, want no location error", err)
		}
		if strings.Contains(buf.String(), "Enter selection") {
			t.Fatalf("output = %q, expected no prompt", buf.String())
		}
	})

	t.Run("invalid selection", func(t *testing.T) {
		t.Parallel()

		var buf bytes.Buffer
		_, err := ChoosePathText(strings.NewReader("3\n"), &buf, repoPath, nil, globalPath, nil)
		if err == nil || !strings.Contains(err.Error(), `invalid selection "3"`) {
			t.Fatalf("ChoosePathText() error = %v, want invalid selection", err)
		}
	})
}

func TestTargetFromFlags(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		repoFlag   bool
		globalFlag bool
		want       Target
		wantErr    string
	}{
		{name: "prompt", want: TargetPrompt},
		{name: "repo", repoFlag: true, want: TargetRepo},
		{name: "global", globalFlag: true, want: TargetGlobal},
		{name: "conflict", repoFlag: true, globalFlag: true, wantErr: "cannot use --repo and --global together"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := TargetFromFlags(tt.repoFlag, tt.globalFlag)
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("TargetFromFlags() error = %v, want %q", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("TargetFromFlags() unexpected error: %v", err)
			}
			if got != tt.want {
				t.Fatalf("TargetFromFlags() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestCommandRun(t *testing.T) {
	t.Run("selection 1 creates repo config", func(t *testing.T) {
		repoRoot := t.TempDir()
		if err := os.MkdirAll(filepath.Join(repoRoot, ".git"), 0755); err != nil {
			t.Fatalf("MkdirAll() error: %v", err)
		}

		var buf bytes.Buffer
		in := strings.NewReader("1\n")
		err := (Command{}).run(in, &buf, repoRoot, t.TempDir(), false, TargetPrompt)
		if err != nil {
			t.Fatalf("(Command{}).run() unexpected error: %v", err)
		}

		wantPath := filepath.Join(repoRoot, ".gh-pr-todo.yml")
		if _, err := os.Stat(wantPath); err != nil {
			t.Fatalf("expected file at %s: %v", wantPath, err)
		}
		if !strings.Contains(buf.String(), "Created") {
			t.Fatalf("output = %q, expected success message", buf.String())
		}
	})

	t.Run("selection 2 creates global config", func(t *testing.T) {
		userConfigDir := t.TempDir()
		var buf bytes.Buffer
		in := strings.NewReader("2\n")
		err := (Command{}).run(in, &buf, t.TempDir(), userConfigDir, false, TargetPrompt)
		if err != nil {
			t.Fatalf("(Command{}).run() unexpected error: %v", err)
		}

		wantPath := filepath.Join(userConfigDir, "gh-pr-todo", "config.yml")
		if _, err := os.Stat(wantPath); err != nil {
			t.Fatalf("expected file at %s: %v", wantPath, err)
		}
		if !strings.Contains(buf.String(), "Created") {
			t.Fatalf("output = %q, expected success message", buf.String())
		}
	})

	t.Run("repo target creates repo config without prompt", func(t *testing.T) {
		repoRoot := t.TempDir()
		if err := os.MkdirAll(filepath.Join(repoRoot, ".git"), 0755); err != nil {
			t.Fatalf("MkdirAll() error: %v", err)
		}

		var buf bytes.Buffer
		err := (Command{}).run(strings.NewReader(""), &buf, repoRoot, t.TempDir(), false, TargetRepo)
		if err != nil {
			t.Fatalf("(Command{}).run() unexpected error: %v", err)
		}

		wantPath := filepath.Join(repoRoot, ".gh-pr-todo.yml")
		if _, err := os.Stat(wantPath); err != nil {
			t.Fatalf("expected file at %s: %v", wantPath, err)
		}
		if strings.Contains(buf.String(), "Enter selection") {
			t.Fatalf("output = %q, expected no prompt", buf.String())
		}
	})

	t.Run("global target creates global config without prompt", func(t *testing.T) {
		userConfigDir := t.TempDir()
		var buf bytes.Buffer
		err := (Command{}).run(strings.NewReader(""), &buf, filepath.Join(t.TempDir(), "missing"), userConfigDir, false, TargetGlobal)
		if err != nil {
			t.Fatalf("(Command{}).run() unexpected error: %v", err)
		}

		wantPath := filepath.Join(userConfigDir, "gh-pr-todo", "config.yml")
		if _, err := os.Stat(wantPath); err != nil {
			t.Fatalf("expected file at %s: %v", wantPath, err)
		}
		if strings.Contains(buf.String(), "Enter selection") {
			t.Fatalf("output = %q, expected no prompt", buf.String())
		}
	})

	t.Run("repo target outside repo returns error without prompt", func(t *testing.T) {
		var buf bytes.Buffer
		err := (Command{}).run(strings.NewReader(""), &buf, t.TempDir(), t.TempDir(), false, TargetRepo)
		if err == nil || !strings.Contains(err.Error(), "Git repository") {
			t.Fatalf("(Command{}).run() error = %v, want Git repository error", err)
		}
		if strings.Contains(buf.String(), "Enter selection") {
			t.Fatalf("output = %q, expected no prompt", buf.String())
		}
	})

	t.Run("global target without user config dir returns error without prompt", func(t *testing.T) {
		var buf bytes.Buffer
		err := (Command{}).run(strings.NewReader(""), &buf, filepath.Join(t.TempDir(), "missing"), "", false, TargetGlobal)
		if err == nil || !strings.Contains(err.Error(), "user config directory not available") {
			t.Fatalf("(Command{}).run() error = %v, want user config dir error", err)
		}
		if strings.Contains(buf.String(), "Enter selection") {
			t.Fatalf("output = %q, expected no prompt", buf.String())
		}
	})

	t.Run("selection without trailing newline is accepted", func(t *testing.T) {
		userConfigDir := t.TempDir()
		var buf bytes.Buffer
		in := strings.NewReader("2")
		err := (Command{}).run(in, &buf, t.TempDir(), userConfigDir, false, TargetPrompt)
		if err != nil {
			t.Fatalf("(Command{}).run() unexpected error: %v", err)
		}

		wantPath := filepath.Join(userConfigDir, "gh-pr-todo", "config.yml")
		if _, err := os.Stat(wantPath); err != nil {
			t.Fatalf("expected file at %s: %v", wantPath, err)
		}
	})

	t.Run("existing file without force returns error", func(t *testing.T) {
		repoRoot := t.TempDir()
		if err := os.MkdirAll(filepath.Join(repoRoot, ".git"), 0755); err != nil {
			t.Fatalf("MkdirAll() error: %v", err)
		}
		// Create the config file first
		configPath := filepath.Join(repoRoot, ".gh-pr-todo.yml")
		if err := os.WriteFile(configPath, []byte("original"), 0644); err != nil {
			t.Fatalf("WriteFile() error: %v", err)
		}

		var buf bytes.Buffer
		in := strings.NewReader("1\n")
		err := (Command{}).run(in, &buf, repoRoot, t.TempDir(), false, TargetPrompt)
		if err == nil {
			t.Fatal("(Command{}).run() expected error for existing file without force")
		}
		if !strings.Contains(err.Error(), "--force") {
			t.Fatalf("(Command{}).run() error = %q, expected to mention --force", err.Error())
		}
		// Content preserved
		data, err := os.ReadFile(configPath)
		if err != nil {
			t.Fatalf("ReadFile() error: %v", err)
		}
		if string(data) != "original" {
			t.Fatalf("expected preserved content %q, got %q", "original", string(data))
		}
	})

	t.Run("existing narrow repo config returns error", func(t *testing.T) {
		repoRoot := t.TempDir()
		if err := os.MkdirAll(filepath.Join(repoRoot, ".git"), 0755); err != nil {
			t.Fatalf("MkdirAll() error: %v", err)
		}
		narrowDir := filepath.Join(repoRoot, ".github")
		if err := os.MkdirAll(narrowDir, 0755); err != nil {
			t.Fatalf("MkdirAll() error: %v", err)
		}
		narrowPath := filepath.Join(narrowDir, "gh-pr-todo.yml")
		if err := os.WriteFile(narrowPath, []byte("original"), 0644); err != nil {
			t.Fatalf("WriteFile() error: %v", err)
		}

		var buf bytes.Buffer
		in := strings.NewReader("1\n")
		err := (Command{}).run(in, &buf, repoRoot, t.TempDir(), false, TargetPrompt)
		if err == nil {
			t.Fatal("(Command{}).run() expected error for existing narrow repo config")
		}
		if !strings.Contains(err.Error(), narrowPath) || !strings.Contains(err.Error(), "takes precedence") {
			t.Fatalf("(Command{}).run() error = %q, expected narrow config precedence message", err.Error())
		}
		rootPath := filepath.Join(repoRoot, ".gh-pr-todo.yml")
		if _, err := os.Stat(rootPath); !os.IsNotExist(err) {
			t.Fatalf("root config should not be created, stat err = %v", err)
		}
	})

	t.Run("existing file with force overwrites", func(t *testing.T) {
		repoRoot := t.TempDir()
		if err := os.MkdirAll(filepath.Join(repoRoot, ".git"), 0755); err != nil {
			t.Fatalf("MkdirAll() error: %v", err)
		}
		// Create the config file first
		configPath := filepath.Join(repoRoot, ".gh-pr-todo.yml")
		if err := os.WriteFile(configPath, []byte("original"), 0644); err != nil {
			t.Fatalf("WriteFile() error: %v", err)
		}

		var buf bytes.Buffer
		in := strings.NewReader("1\n")
		err := (Command{}).run(in, &buf, repoRoot, t.TempDir(), true, TargetPrompt)
		if err != nil {
			t.Fatalf("(Command{}).run() with force unexpected error: %v", err)
		}
		// Content should be default config now
		data, err := os.ReadFile(configPath)
		if err != nil {
			t.Fatalf("ReadFile() error: %v", err)
		}
		cfg, err := config.Parse(data, configPath)
		if err != nil {
			t.Fatalf("Parse(overwritten) error: %v", err)
		}
		if cfg.Severities["TODO"] != todotype.SeverityNotice {
			t.Fatalf("expected TODO=notice after overwrite, got %v", cfg.Severities["TODO"])
		}
	})

	t.Run("invalid selection returns error", func(t *testing.T) {
		var buf bytes.Buffer
		in := strings.NewReader("3\n")
		err := (Command{}).run(in, &buf, t.TempDir(), t.TempDir(), false, TargetPrompt)
		if err == nil {
			t.Fatal("(Command{}).run() expected error for invalid selection")
		}
		if !strings.Contains(err.Error(), "invalid selection") {
			t.Fatalf("(Command{}).run() error = %q, expected 'invalid selection'", err.Error())
		}
	})

	t.Run("EOF returns error", func(t *testing.T) {
		var buf bytes.Buffer
		in := strings.NewReader("") // EOF on first read
		err := (Command{}).run(in, &buf, t.TempDir(), t.TempDir(), false, TargetPrompt)
		if err == nil {
			t.Fatal("(Command{}).run() expected error for EOF")
		}
	})

	t.Run("empty input returns error", func(t *testing.T) {
		var buf bytes.Buffer
		in := strings.NewReader("\n") // Just newline = empty after trim
		err := (Command{}).run(in, &buf, t.TempDir(), t.TempDir(), false, TargetPrompt)
		if err == nil {
			t.Fatal("(Command{}).run() expected error for empty input")
		}
		if !strings.Contains(err.Error(), "no input") {
			t.Fatalf("(Command{}).run() error = %q, expected 'no input'", err.Error())
		}
	})

	t.Run("local selection outside repo returns error", func(t *testing.T) {
		var buf bytes.Buffer
		in := strings.NewReader("1\n")
		cwd := t.TempDir() // No .git directory
		err := (Command{}).run(in, &buf, cwd, t.TempDir(), false, TargetPrompt)
		if err == nil {
			t.Fatal("(Command{}).run() expected error for local outside repo")
		}
		if !strings.Contains(err.Error(), "Git repository") {
			t.Fatalf("(Command{}).run() error = %q, expected 'Git repository'", err.Error())
		}
	})
}

func TestParseFlagsErrors(t *testing.T) {
	t.Parallel()
	flagSetWith := func(names ...string) *pflag.FlagSet {
		fs := pflag.NewFlagSet("test", pflag.ContinueOnError)
		fs.SetOutput(io.Discard)
		for _, name := range names {
			fs.Bool(name, false, "")
		}
		return fs
	}

	tests := []struct {
		name    string
		fs      *pflag.FlagSet
		args    []string
		wantErr string
	}{
		{name: "unknown flag", fs: NewFlagSet(), args: []string{"--bogus"}, wantErr: "unknown flag: --bogus"},
		{name: "missing force flag", fs: flagSetWith(), wantErr: "force"},
		{name: "missing repo flag", fs: flagSetWith("force"), wantErr: "repo"},
		{name: "missing global flag", fs: flagSetWith("force", "repo"), wantErr: "global"},
		{name: "missing help flag", fs: flagSetWith("force", "repo", "global"), wantErr: "help"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if _, err := ParseFlags(tt.fs, tt.args); err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("ParseFlags() error = %v, want containing %q", err, tt.wantErr)
			}
		})
	}
}

func TestCommandExecuteErrors(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		args    []string
		getwd   func() (string, error)
		wantErr string
	}{
		{name: "invalid flag", args: []string{"--bogus"}, wantErr: "unknown flag: --bogus"},
		{name: "conflicting targets", args: []string{"--repo", "--global"}, wantErr: "cannot use --repo and --global together"},
		{
			name:    "working directory unavailable",
			getwd:   func() (string, error) { return "", errors.New("getwd boom") },
			wantErr: "Error getting current directory: getwd boom",
		},
		{
			name:    "repo target outside repository",
			args:    []string{"--repo"},
			getwd:   func() (string, error) { return t.TempDir(), nil },
			wantErr: "repo config requires a Git repository",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var out, errOut bytes.Buffer
			cmd := Command{
				In:            strings.NewReader(""),
				Out:           &out,
				ErrOut:        &errOut,
				Getwd:         tt.getwd,
				UserConfigDir: func() (string, error) { return "", errors.New("no config dir") },
			}

			if code := cmd.Execute(tt.args); code != 1 {
				t.Fatalf("Execute(%q) exit code = %d, want 1", tt.args, code)
			}
			if out.Len() != 0 {
				t.Fatalf("stdout = %q, want empty", out.String())
			}
			if !strings.Contains(errOut.String(), tt.wantErr) {
				t.Fatalf("stderr = %q, want containing %q", errOut.String(), tt.wantErr)
			}
		})
	}
}

func TestCommandDefaultsToProcessEnvironment(t *testing.T) {
	t.Parallel()
	var buf bytes.Buffer
	cmd := Command{}

	gotWd, gotWdErr := cmd.getcwd()
	wantWd, wantWdErr := os.Getwd()
	if gotWd != wantWd || (gotWdErr == nil) != (wantWdErr == nil) {
		t.Fatalf("getcwd() = (%q, %v), want (%q, %v)", gotWd, gotWdErr, wantWd, wantWdErr)
	}
	gotDir, gotDirErr := cmd.userConfigDir()
	wantDir, wantDirErr := os.UserConfigDir()
	if gotDir != wantDir || (gotDirErr == nil) != (wantDirErr == nil) {
		t.Fatalf("userConfigDir() = (%q, %v), want (%q, %v)", gotDir, gotDirErr, wantDir, wantDirErr)
	}

	tests := []struct {
		name string
		got  io.Writer
		want io.Writer
	}{
		{name: "out defaults to stdout", got: cmd.outWriter(), want: os.Stdout},
		{name: "err defaults to stderr", got: cmd.errWriter(), want: os.Stderr},
		{name: "usage defaults to stdout", got: cmd.usageWriter(), want: os.Stdout},
		{name: "usage follows out", got: Command{Out: &buf}.usageWriter(), want: &buf},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.got != tt.want {
				t.Fatalf("writer = %v, want %v", tt.got, tt.want)
			}
		})
	}
}

func TestEnsureNoRepoNarrowConfig(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		setup   func(t *testing.T, repoRoot string)
		wantErr string
	}{
		{name: "outside repository", wantErr: ""},
		{name: "repository without narrow config", setup: func(t *testing.T, repoRoot string) { mkdirAll(t, repoRoot, ".git") }},
		{
			name: "narrow config exists",
			setup: func(t *testing.T, repoRoot string) {
				mkdirAll(t, repoRoot, ".git", ".github")
				writeFile(t, filepath.Join(repoRoot, ".github", "gh-pr-todo.yml"))
			},
			wantErr: "takes precedence",
		},
		{
			name: "narrow config cannot be checked",
			setup: func(t *testing.T, repoRoot string) {
				mkdirAll(t, repoRoot, ".git")
				writeFile(t, filepath.Join(repoRoot, ".github"))
			},
			wantErr: "checking ",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			repoRoot := t.TempDir()
			if tt.setup != nil {
				tt.setup(t, repoRoot)
			}
			err := EnsureNoRepoNarrowConfig(repoRoot, filepath.Join(repoRoot, ".gh-pr-todo.yml"))
			if tt.wantErr == "" {
				if err != nil {
					t.Fatalf("EnsureNoRepoNarrowConfig() unexpected error: %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("EnsureNoRepoNarrowConfig() error = %v, want containing %q", err, tt.wantErr)
			}
		})
	}
}

func mkdirAll(t *testing.T, root string, dirs ...string) {
	t.Helper()
	for _, dir := range dirs {
		if err := os.MkdirAll(filepath.Join(root, dir), 0755); err != nil {
			t.Fatalf("MkdirAll() error: %v", err)
		}
	}
}

func writeFile(t *testing.T, path string) {
	t.Helper()
	if err := os.WriteFile(path, []byte("severity: {}\n"), 0644); err != nil {
		t.Fatalf("WriteFile() error: %v", err)
	}
}

func TestChoosePathTextRejectsUnavailableGlobal(t *testing.T) {
	t.Parallel()
	var buf bytes.Buffer
	_, err := ChoosePathText(strings.NewReader("2\n"), &buf, "repo/.gh-pr-todo.yml", nil, "", nil)
	if err == nil || err.Error() != "user config directory not available" {
		t.Fatalf("ChoosePathText() error = %v, want user config directory error", err)
	}
}

type failingReader struct{}

func (failingReader) Read([]byte) (int, error) { return 0, errors.New("read boom") }

func TestChoosePathInteractive(t *testing.T) {
	t.Parallel()
	const repoPath = "repo/.gh-pr-todo.yml"
	const globalPath = "config/gh-pr-todo/config.yml"
	tests := []struct {
		name      string
		in        io.Reader
		repoErr   error
		globalErr error
		want      string
		wantErr   string
	}{
		{name: "enter selects first option", in: strings.NewReader("\r"), want: repoPath},
		{name: "arrow down selects global", in: strings.NewReader("\x1b[B\r"), want: globalPath},
		{name: "only global available", in: strings.NewReader("\r"), repoErr: errors.New("no repo"), want: globalPath},
		{name: "ctrl-c aborts", in: strings.NewReader("\x03"), wantErr: "init aborted"},
		{name: "input failure", in: failingReader{}, wantErr: "failed to read input: "},
		{name: "no location available", in: strings.NewReader(""), repoErr: errors.New("no repo"), globalErr: errors.New("no dir"), wantErr: "no config file location available"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var out bytes.Buffer
			got, err := ChoosePathInteractive(tt.in, &out, repoPath, tt.repoErr, globalPath, tt.globalErr)
			if tt.wantErr != "" {
				if err == nil || !strings.HasPrefix(err.Error(), tt.wantErr) {
					t.Fatalf("ChoosePathInteractive() error = %v, want prefix %q", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("ChoosePathInteractive() unexpected error: %v", err)
			}
			if got != tt.want {
				t.Fatalf("ChoosePathInteractive() = %q, want %q", got, tt.want)
			}
		})
	}
}
