package main

import (
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/Suree33/gh-pr-todo/internal/config"
	ghclient "github.com/Suree33/gh-pr-todo/internal/github"
	"github.com/Suree33/gh-pr-todo/internal/initcmd"
	"github.com/Suree33/gh-pr-todo/internal/output"
	"github.com/Suree33/gh-pr-todo/internal/pathfilter"
	"github.com/Suree33/gh-pr-todo/internal/policyresolve"
	"github.com/Suree33/gh-pr-todo/internal/scan"
	"github.com/Suree33/gh-pr-todo/internal/todotype"
	"github.com/Suree33/gh-pr-todo/pkg/types"
	"github.com/briandowns/spinner"
	"github.com/spf13/pflag"
)

type groupBy string

const (
	groupByNone groupBy = ""
	groupByFile groupBy = "file"
	groupByType groupBy = "type"
)

func (g *groupBy) Set(value string) error {
	switch strings.ToLower(value) {
	case string(groupByFile):
		*g = groupByFile
		return nil
	case string(groupByType):
		*g = groupByType
		return nil
	default:
		return fmt.Errorf("invalid value %q for --group-by (allowed: \"file\", \"type\")", value)
	}
}

func (g *groupBy) String() string { return string(*g) }
func (g *groupBy) Type() string   { return "group-by" }

func (g groupBy) outputGrouping() output.Grouping {
	switch g {
	case groupByFile:
		return output.GroupingFile
	case groupByType:
		return output.GroupingType
	default:
		return output.GroupingNone
	}
}

func registerFlags(fs *pflag.FlagSet, repo *string, nameOnly, isCount, isJSON *bool, jsonFile *string, isHelp, noCIFail, useHeadConfig *bool, groupBy *groupBy, sevFlag *severityFlag, ignoreFlag *ignoreFlag, ignorePathFlag *ignorePathFlag) {
	fs.StringVarP(repo, "repo", "R", "", "Select another repository using the [HOST/]OWNER/REPO format; requires a PR number, URL, or branch argument")
	fs.BoolVar(nameOnly, "name-only", false, "Display only names of the files containing TODO-style comments; takes precedence over --count")
	fs.BoolVarP(isCount, "count", "c", false, "Display only the number of TODO-style comments")
	fs.BoolVar(isJSON, "json", false, "Display machine-readable JSON output")
	fs.StringVar(jsonFile, "json-file", "", "Write machine-readable JSON to PATH in addition to the selected stdout output")
	fs.BoolVarP(isHelp, "help", "h", false, "Display help information")
	fs.BoolVar(noCIFail, "no-ci-fail", false, "Disable non-zero exit when error-level TODOs are found in CI")
	fs.BoolVar(useHeadConfig, "use-head-config", false, "Let the PR head revision's remote config take precedence over the base revision's; by default head config is ignored so a PR cannot loosen its own checks")
	fs.Var(groupBy, "group-by", "Group TODO-style comments by: \"file\" or \"type\"")
	fs.Var(sevFlag, "severity", "Override severity for one or more TODO types. Format: LEVEL=TYPE[,TYPE...] (e.g. --severity warning=TODO,HACK)")
	fs.Var(ignoreFlag, "ignore", "Ignore specified TODO marker types (comma-separated, repeatable). These types are not detected or reported. Example: --ignore NOTE,HACK")
	fs.Var(ignorePathFlag, "ignore-path", "Ignore files matching a repository-relative glob pattern (repeatable, extends ignore_paths). Example: --ignore-path 'vendor/**'")
}

// snapshot is the PR view a run scans and loads remote config from.
type snapshot interface {
	scan.Source
	config.RemoteConfigFetcher
	// PrefetchDiff starts the diff fetch so it overlaps remote config loading.
	PrefetchDiff()
}

// deps holds the process-level dependencies of a run so tests can replace them.
type deps struct {
	getwd         func() (string, error)
	userConfigDir func() (string, error)
	newSnapshot   func(repo, pr string) snapshot
}

var defaultDeps = deps{
	getwd:         os.Getwd,
	userConfigDir: os.UserConfigDir,
	newSnapshot:   newGitHubSnapshot,
}

func newGitHubSnapshot(repo, pr string) snapshot {
	return ghclient.NewClient().NewSnapshot(repo, pr)
}

func execute(args []string, in io.Reader, out, errOut io.Writer) int {
	return executeWith(defaultDeps, args, in, out, errOut)
}

func executeWith(d deps, args []string, in io.Reader, out, errOut io.Writer) int {
	// Check for init subcommand before the main pflag parsing, so "init"
	// is not treated as a PR/branch argument.
	if len(args) > 0 && args[0] == "init" {
		return initcmd.Command{
			In:            in,
			Out:           out,
			ErrOut:        errOut,
			UsageOut:      out,
			Getwd:         d.getwd,
			UserConfigDir: d.userConfigDir,
		}.Execute(args[1:])
	}

	opts, code, done := parseCLIArgs(args, out, errOut)
	if done {
		return code
	}

	userConfigDir := ""
	if dir, err := d.userConfigDir(); err == nil {
		userConfigDir = dir
	}

	target := policyresolve.ResolveTarget(opts.repo, opts.pr)
	cwd := ""
	if !target.UseRemote {
		var err error
		cwd, err = d.getwd()
		if err != nil {
			fmt.Fprintln(errOut, "Error getting current directory:", err)
			return 1
		}
	}

	snap := d.newSnapshot(target.Repo, target.PR)
	if target.UseRemote {
		snap.PrefetchDiff()
	}
	policy, err := policyresolve.Resolve(snap, policyresolve.Options{
		Target:         target,
		CWD:            cwd,
		UserConfigDir:  userConfigDir,
		CLISeverities:  opts.sevFlag.assignments,
		CLIIgnored:     opts.ignFlag.types,
		CLIIgnorePaths: opts.ignPathFlag.patterns,
		UseHeadConfig:  opts.useHeadConfig,
	})
	if err != nil {
		if target.UseRemote {
			fmt.Fprintln(errOut, "Remote config error:", err)
		} else {
			fmt.Fprintln(errOut, "Config error:", err)
		}
		return 1
	}

	gha := isGitHubActions()
	result, err := runScanAndOutput(snap, opts, gha, policy, out, errOut)
	if err != nil {
		fmt.Fprintln(errOut, err)
	}
	return exitCode(err, result.ciFailingCount, isCI(), opts.noCIFail)
}

type outputMode int

const (
	outputModeDefault outputMode = iota
	outputModeJSON
	outputModeNameOnly
	outputModeCount
)

func selectOutputMode(opts cliOptions) outputMode {
	switch {
	case opts.nameOnly:
		return outputModeNameOnly
	case opts.isCount:
		return outputModeCount
	case opts.isJSON:
		return outputModeJSON
	default:
		return outputModeDefault
	}
}

type cliOptions struct {
	repo          string
	pr            string
	nameOnly      bool
	isCount       bool
	isJSON        bool
	jsonFile      string
	noCIFail      bool
	useHeadConfig bool
	groupBy       groupBy
	sevFlag       *severityFlag
	ignFlag       *ignoreFlag
	ignPathFlag   *ignorePathFlag
}

func parseCLIArgs(args []string, out, errOut io.Writer) (cliOptions, int, bool) {
	// Use ContinueOnError so we can print a clear error and exit code 1
	// instead of pflag's default ExitOnError (exit code 2).
	fs := pflag.NewFlagSet("gh pr-todo", pflag.ContinueOnError)
	fs.SetOutput(io.Discard)

	opts := cliOptions{
		groupBy:     groupByNone,
		sevFlag:     newSeverityFlag(),
		ignFlag:     newIgnoreFlag(),
		ignPathFlag: newIgnorePathFlag(),
	}
	var isHelp bool
	registerFlags(fs, &opts.repo, &opts.nameOnly, &opts.isCount, &opts.isJSON, &opts.jsonFile, &isHelp, &opts.noCIFail, &opts.useHeadConfig, &opts.groupBy, opts.sevFlag, opts.ignFlag, opts.ignPathFlag)

	if err := fs.Parse(args); err != nil {
		fmt.Fprintln(errOut, err)
		return cliOptions{}, 1, true
	}

	if isHelp {
		printUsageTo(out, fs)
		return cliOptions{}, 0, true
	}
	if fs.Changed("json-file") && opts.jsonFile == "" {
		fmt.Fprintln(errOut, "invalid --json-file: file path is empty")
		return cliOptions{}, 1, true
	}

	posArgs := fs.Args()
	switch len(posArgs) {
	case 0:
		if opts.repo != "" {
			fmt.Fprintf(errOut, "%s%s\n", output.Red("✗"), " PR number, branch, or URL required when specifying repository\n")
			printUsageTo(errOut, fs)
			return cliOptions{}, 1, true
		}
		opts.pr = ""
	case 1:
		opts.pr = posArgs[0]
	default:
		fmt.Fprintf(errOut, "%s%s\n", output.Red("✗"), " Too many arguments\n")
		printUsageTo(errOut, fs)
		return cliOptions{}, 1, true
	}

	return opts, 0, false
}

// runResult groups the scan findings and counts from a run.
type runResult struct {
	todos          []types.TODO
	totalCount     int
	ciFailingCount int
}

// severityFlag accumulates --severity LEVEL=TYPE[,TYPE...] flag values.
// Each flag adds one or more type→severity assignments; later assignments
// for the same type (case-insensitive) replace earlier ones (last-wins).
type severityFlag struct {
	assignments map[string]todotype.Severity
}

func newSeverityFlag() *severityFlag {
	return &severityFlag{assignments: make(map[string]todotype.Severity)}
}

func (s *severityFlag) String() string {
	return fmt.Sprintf("%v", s.assignments)
}

func (s *severityFlag) Set(val string) error {
	eq := strings.IndexByte(val, '=')
	if eq < 0 {
		return fmt.Errorf("invalid --severity %q: expected LEVEL=TYPE[,TYPE...] (e.g. warning=TODO,HACK)", val)
	}

	levelStr := strings.TrimSpace(val[:eq])
	typesStr := strings.TrimSpace(val[eq+1:])

	if levelStr == "" {
		return fmt.Errorf("invalid --severity %q: severity level is empty", val)
	}
	if typesStr == "" {
		return fmt.Errorf("invalid --severity %q: type list is empty", val)
	}

	severity, ok := todotype.ParseSeverity(levelStr)
	if !ok {
		return fmt.Errorf("invalid severity level %q in --severity %q: allowed values are notice, warning, error", levelStr, val)
	}

	rawTypes := strings.Split(typesStr, ",")
	normalizedTypes := todotype.NormalizeConfiguredTypes(rawTypes)
	pending := make(map[string]todotype.Severity)
	for i, normalizedType := range normalizedTypes {
		rawType := strings.TrimSpace(rawTypes[i])
		if normalizedType == "" {
			return fmt.Errorf("invalid --severity %q: type name is empty", val)
		}
		if strings.ContainsRune(rawType, '=') {
			return fmt.Errorf("invalid --severity %q: type name %q must not contain '='", val, rawType)
		}
		// Normalize type to uppercase for last-wins semantics across flags.
		pending[normalizedType] = severity
	}
	for todoType, severity := range pending {
		s.assignments[todoType] = severity
	}

	return nil
}

func (s *severityFlag) Type() string { return "severity" }

// ignoreFlag accumulates --ignore TYPE[,TYPE...] flag values.
// Each flag adds one or more type names to the ignore set.
type ignoreFlag struct {
	types []string
}

func newIgnoreFlag() *ignoreFlag {
	return &ignoreFlag{}
}

func (f *ignoreFlag) String() string {
	return strings.Join(f.types, ",")
}

func (f *ignoreFlag) Set(val string) error {
	rawTypes := strings.Split(val, ",")
	normalizedTypes := todotype.NormalizeConfiguredTypes(rawTypes)
	for i, normalizedType := range normalizedTypes {
		rawType := strings.TrimSpace(rawTypes[i])
		if normalizedType == "" {
			return fmt.Errorf("invalid --ignore %q: type name is empty", val)
		}
		if strings.ContainsRune(rawType, '=') {
			return fmt.Errorf("invalid --ignore %q: type name %q must not contain '='", val, rawType)
		}
		f.types = append(f.types, normalizedType)
	}
	return nil
}

func (f *ignoreFlag) Type() string { return "ignore" }

// ignorePathFlag accumulates repeatable --ignore-path glob values. Each value
// is one literal pattern; unlike --ignore, commas are not separators.
type ignorePathFlag struct {
	patterns []string
}

func newIgnorePathFlag() *ignorePathFlag {
	return &ignorePathFlag{}
}

func (f *ignorePathFlag) String() string {
	return strings.Join(f.patterns, ",")
}

func (f *ignorePathFlag) Set(val string) error {
	normalized, err := pathfilter.NormalizePattern(val)
	if err != nil {
		return fmt.Errorf("invalid --ignore-path %q: %w", val, err)
	}
	f.patterns = append(f.patterns, normalized)
	return nil
}

func (f *ignorePathFlag) Type() string { return "ignore-path" }

// newRunResult computes a runResult from a TODO slice using the given policy.
func newRunResult(todos []types.TODO, policy todotype.Policy) runResult {
	return runResult{
		todos:          todos,
		totalCount:     len(todos),
		ciFailingCount: policy.CountCIFailing(todos),
	}
}

func exitCode(err error, ciFailingCount int, ci, noCIFail bool) int {
	if err != nil {
		return 1
	}
	if ci && !noCIFail && ciFailingCount > 0 {
		return 1
	}
	return 0
}

func isCI() bool {
	if isGitHubActions() {
		return true
	}
	v := strings.TrimSpace(os.Getenv("CI"))
	ok, err := strconv.ParseBool(v)
	return err == nil && ok
}

func isGitHubActions() bool {
	v := strings.TrimSpace(os.Getenv("GITHUB_ACTIONS"))
	ok, err := strconv.ParseBool(v)
	return err == nil && ok
}

func printUsageTo(w io.Writer, fs *pflag.FlagSet) {
	fmt.Fprintf(w, "%s\n\n", "View TODO-style comments in the PR diff.")
	fmt.Fprintf(w, "%s\n", output.Bold("USAGE"))
	fmt.Fprintf(w, "  %s\n", "gh pr-todo [<number> | <url> | <branch>] [flags]")
	fmt.Fprintf(w, "  %s\n\n", "gh pr-todo init [--repo | --global] [--force]")
	fmt.Fprintf(w, "%s\n", output.Bold("COMMANDS"))
	fmt.Fprintf(w, "  %s\n", "init    Create a default config file")
	fmt.Fprintf(w, "  %s\n\n", "        Run 'gh pr-todo init --help' for details.")
	fmt.Fprintf(w, "%s\n", output.Bold("FLAGS"))
	maxLen := 0
	fs.VisitAll(func(f *pflag.Flag) {
		nameLen := len(f.Name)
		if f.Shorthand != "" {
			nameLen += len(f.Shorthand) + 2
		}
		if nameLen > maxLen {
			maxLen = nameLen
		}
	})
	fs.VisitAll(func(f *pflag.Flag) {
		if f.Shorthand != "" {
			fmt.Fprintf(w, "  -%-*s, --%-*s %s\n", len(f.Shorthand), f.Shorthand, maxLen+2, f.Name, f.Usage)
		} else {
			fmt.Fprintf(w, "      --%-*s %s\n", maxLen+2, f.Name, f.Usage)
		}
	})
	fmt.Fprintln(w)
	fmt.Fprintf(w, "%s\n", output.Bold("ENVIRONMENT"))
	fmt.Fprintf(w, "  %s\n", "CI               When truthy (e.g. \"1\", \"true\"), exits non-zero if any")
	fmt.Fprintf(w, "  %s\n", "                 error-level TODO is found. By default, no built-in")
	fmt.Fprintf(w, "  %s\n", "                 keyword maps to error-level, so CI does not fail.")
	fmt.Fprintf(w, "  %s\n", "                 Use --no-ci-fail to disable even if error-level types exist.")
	fmt.Fprintf(w, "  %s\n", "GITHUB_ACTIONS   When truthy, emits GitHub Actions workflow annotations.")
	fmt.Fprintf(w, "  %s\n", "                 Implies CI=true; --no-ci-fail suppresses error-level exits.")
	fmt.Fprintf(w, "  %s\n\n", "                 Only emitted in the default mode; --count, --name-only, and --json stay machine-readable.")
	fmt.Fprintf(w, "%s\n", output.Bold("OUTPUT MODES"))
	fmt.Fprintf(w, "  %s\n", "If multiple machine-readable flags are specified, --name-only takes precedence")
	fmt.Fprintf(w, "  %s\n", "over --count, and --count takes precedence over --json. --group-by only applies")
	fmt.Fprintf(w, "  %s\n", "to the default human-readable output. --json-file PATH is additive: it writes")
	fmt.Fprintf(w, "  %s\n\n", "the JSON schema to PATH while stdout keeps the selected output mode.")
	fmt.Fprintf(w, "%s\n", output.Bold("SEVERITY OVERRIDES"))
	fmt.Fprintf(w, "  %s\n", "Use --severity LEVEL=TYPE[,TYPE...] to override severities.")
	fmt.Fprintf(w, "  %s\n", "Affects workflow annotation levels and CI exits for error-level types.")
	fmt.Fprintf(w, "  %s\n\n", "Example: --severity warning=TODO,HACK --severity error=FIXME")
	fmt.Fprintf(w, "%s\n", output.Bold("IGNORE TYPES"))
	fmt.Fprintf(w, "  %s\n", "Use --ignore TYPE[,TYPE...] to exclude marker types from detection.")
	fmt.Fprintf(w, "  %s\n", "Ignored types are not parsed or reported in any mode (default output,")
	fmt.Fprintf(w, "  %s\n", "--count, --name-only, --json, --group-by, annotations, CI failure counts).")
	fmt.Fprintf(w, "  %s\n\n", "Example: --ignore NOTE,HACK")
	fmt.Fprintf(w, "%s\n", output.Bold("IGNORE PATHS"))
	fmt.Fprintf(w, "  %s\n", "Use --ignore-path PATTERN to exclude files matching a repository-relative glob.")
	fmt.Fprintf(w, "  %s\n", "Repeatable; each value is one pattern and commas are not separators.")
	fmt.Fprintf(w, "  %s\n", "Extends configured ignore_paths and affects every output mode, annotations,")
	fmt.Fprintf(w, "  %s\n\n", "and CI failure counts. Example: --ignore-path 'vendor/**'")
	fmt.Fprintf(w, "%s\n", output.Bold("CONFIGURATION"))
	fmt.Fprintf(w, "  %s\n", "Severity overrides, ignored types, and ignored paths can be configured in YAML config files.")
	fmt.Fprintf(w, "  %s\n", "Configured custom types are detected alongside the built-in markers.")
	fmt.Fprintf(w, "  %s\n", "Schema:")
	fmt.Fprintf(w, "  %s\n", "  severity:")
	fmt.Fprintf(w, "  %s\n", "    notice|warning|error: [TYPE...]")
	fmt.Fprintf(w, "  %s\n", "  ignore:")
	fmt.Fprintf(w, "  %s\n", "    - TYPE")
	fmt.Fprintf(w, "  %s\n", "  ignore_paths:")
	fmt.Fprintf(w, "  %s\n", "    - GLOB")
	fmt.Fprintf(w, "  %s\n", "Empty lists are allowed and ignored; a type may not appear under multiple severity levels.")
	fmt.Fprintf(w, "  %s\n", "Globs match full repository-relative destination paths; '*' and '?' do not cross")
	fmt.Fprintf(w, "  %s\n", "'/', while '**' crosses directories. Brace expansion, catch-all, overlong,")
	fmt.Fprintf(w, "  %s\n", "and excessive pattern sets are rejected.")
	fmt.Fprintf(w, "  %s\n", "Config file paths and precedence (each existing file replaces earlier ones):")
	fmt.Fprintf(w, "  %s\n", "  1. user config dir/gh-pr-todo/config.yml (global)")
	fmt.Fprintf(w, "  %s\n", "  2. <repo>/.gh-pr-todo.yml (repo root)")
	fmt.Fprintf(w, "  %s\n", "  3. <repo>/.github/gh-pr-todo.yml (narrower repo config)")
	fmt.Fprintf(w, "  %s\n", "  4. CLI --severity, --ignore, and --ignore-path flags (highest priority)")
	fmt.Fprintf(w, "  %s\n", "When targeting another repository with --repo or a PR URL,")
	fmt.Fprintf(w, "  %s\n", "remote config replaces global config when found:")
	fmt.Fprintf(w, "  %s\n", "  1. remote PR head branch config (only with --use-head-config)")
	fmt.Fprintf(w, "  %s\n", "  2. remote PR base branch config")
	fmt.Fprintf(w, "  %s\n", "  3. remote default branch config")
	fmt.Fprintf(w, "  %s\n", "  4. global config (fallback only when no remote config exists)")
	fmt.Fprintf(w, "  %s\n", "  5. CLI --severity, --ignore, and --ignore-path flags (highest priority)")
	fmt.Fprintf(w, "  %s\n", "Example config:  # .gh-pr-todo.yml")
	fmt.Fprintf(w, "  %s\n", "severity:")
	fmt.Fprintf(w, "  %s\n", "  warning:")
	fmt.Fprintf(w, "  %s\n", "    - TODO")
	fmt.Fprintf(w, "  %s\n", "  error:")
	fmt.Fprintf(w, "  %s\n", "    - FIXME")
	fmt.Fprintf(w, "  %s\n", "ignore:")
	fmt.Fprintf(w, "  %s\n", "  - NOTE")
	fmt.Fprintf(w, "  %s\n", "ignore_paths:")
	fmt.Fprintf(w, "  %s\n", "  - vendor/**")
	fmt.Fprintf(w, "  %s\n\n", "  - '**/*.generated.go'")
}

func reportWarnings(w io.Writer, warnings []string) {
	for _, warning := range warnings {
		fmt.Fprintln(w, warning)
	}
}

func writeJSONFile(path string, todos []types.TODO, policy todotype.Policy) error {
	file, err := os.Create(path)
	if err != nil {
		return fmt.Errorf("creating JSON output file %q: %w", path, err)
	}
	return writeJSONAndClose(file, path, todos, policy)
}

func writeJSONAndClose(file io.WriteCloser, path string, todos []types.TODO, policy todotype.Policy) error {
	writeErr := output.WriteJSON(file, todos, policy)
	closeErr := file.Close()
	if writeErr != nil {
		return fmt.Errorf("writing JSON output file %q: %w", path, writeErr)
	}
	if closeErr != nil {
		return fmt.Errorf("closing JSON output file %q: %w", path, closeErr)
	}
	return nil
}

func runScanAndOutput(source scan.Source, opts cliOptions, gha bool, policy todotype.Policy, out, errOut io.Writer) (runResult, error) {
	var result runResult
	var err error
	switch selectOutputMode(opts) {
	case outputModeJSON:
		result, err = runJSON(source, policy, out, errOut)
	case outputModeNameOnly:
		result, err = runNameOnly(source, gha, policy, out, errOut)
	case outputModeCount:
		result, err = runCount(source, policy, out, errOut)
	default:
		result, err = runMain(source, opts.groupBy, gha, policy, out, errOut)
	}
	if err != nil {
		return result, err
	}
	if opts.jsonFile != "" {
		if err := writeJSONFile(opts.jsonFile, result.todos, policy); err != nil {
			return result, err
		}
	}
	return result, nil
}

func runMain(source scan.Source, grouping groupBy, gha bool, policy todotype.Policy, out, errOut io.Writer) (runResult, error) {
	fetchingMsg := " Fetching PR diff..."
	var sp *spinner.Spinner
	if !gha {
		sp = spinner.New(spinner.CharSets[14], 40*time.Millisecond, spinner.WithWriter(out))
		sp.Suffix = fetchingMsg
		sp.Start()
	}
	stopSpinner := func() {
		if sp != nil {
			sp.Stop()
			sp = nil
		}
	}

	reporter := scan.ReportFunc(func(scanResult scan.Result) {
		stopSpinner()
		fmt.Fprintf(out, "%s%s\n", output.Green("✔"), fetchingMsg)
		reportWarnings(errOut, scanResult.Warnings)

		todos := scanResult.TODOs
		if len(todos) == 0 {
			fmt.Fprintf(out, "\nNo TODO-style comments found in the diff.\n")
			return
		}

		fmt.Fprintf(out, output.Bold("\nFound %d TODO-style comment(s)\n\n"), len(todos))
		output.PrintTODOs(out, todos, grouping.outputGrouping(), gha)
		if gha {
			output.PrintWorkflowCommands(out, todos, policy)
		}
	})

	result, err := scan.Collect(source, policy, reporter)
	stopSpinner()

	if err != nil {
		fmt.Fprintf(out, "%s%s\n", output.Red("✗"), fetchingMsg)
		return runResult{}, err
	}
	return newRunResult(result.TODOs, policy), nil
}

func runJSON(source scan.Source, policy todotype.Policy, out, errOut io.Writer) (runResult, error) {
	var writeErr error
	result, err := scan.Collect(source, policy, scan.ReportFunc(func(scanResult scan.Result) {
		reportWarnings(errOut, scanResult.Warnings)
		if err := output.WriteJSON(out, scanResult.TODOs, policy); err != nil {
			writeErr = err
		}
	}))
	if err != nil {
		return runResult{}, err
	}
	if writeErr != nil {
		return runResult{}, fmt.Errorf("writing JSON output: %w", writeErr)
	}
	return newRunResult(result.TODOs, policy), nil
}

func runCount(source scan.Source, policy todotype.Policy, out, errOut io.Writer) (runResult, error) {
	result, err := scan.Collect(source, policy, scan.ReportFunc(func(scanResult scan.Result) {
		reportWarnings(errOut, scanResult.Warnings)
		output.PrintCount(out, scanResult.TODOs)
	}))
	if err != nil {
		return runResult{}, err
	}
	return newRunResult(result.TODOs, policy), nil
}

func runNameOnly(source scan.Source, gha bool, policy todotype.Policy, out, errOut io.Writer) (runResult, error) {
	result, err := scan.Collect(source, policy, scan.ReportFunc(func(scanResult scan.Result) {
		reportWarnings(errOut, scanResult.Warnings)
		output.PrintFileNames(out, scanResult.TODOs, gha)
	}))
	if err != nil {
		return runResult{}, err
	}
	return newRunResult(result.TODOs, policy), nil
}
