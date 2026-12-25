// Copyright 2025 The PipeCD Authors.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package provider

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
)

// applyInterruptGracePeriod is how long a cancelled apply is given to exit after
// it is interrupted. Terraform uses that time to write its state and release the
// state lock, and it is only killed if it is still running afterwards.
var applyInterruptGracePeriod = time.Minute

type options struct {
	noColor  bool
	vars     []string
	varFiles []string

	sharedFlags []string
	initFlags   []string
	planFlags   []string
	applyFlags  []string

	sharedEnvs []string
	initEnvs   []string
	planEnvs   []string
	applyEnvs  []string
}

type Option func(*options)

func WithoutColor() Option {
	return func(opts *options) {
		opts.noColor = true
	}
}

func WithVars(vars []string) Option {
	return func(opts *options) {
		opts.vars = vars
	}
}

func WithVarFiles(files []string) Option {
	return func(opts *options) {
		opts.varFiles = files
	}
}

func WithAdditionalFlags(shared, init, plan, apply []string) Option {
	return func(opts *options) {
		opts.sharedFlags = append(opts.sharedFlags, shared...)
		opts.initFlags = append(opts.initFlags, init...)
		opts.planFlags = append(opts.planFlags, plan...)
		opts.applyFlags = append(opts.applyFlags, apply...)
	}
}

func WithAdditionalEnvs(shared, init, plan, apply []string) Option {
	return func(opts *options) {
		opts.sharedEnvs = append(opts.sharedEnvs, shared...)
		opts.initEnvs = append(opts.initEnvs, init...)
		opts.planEnvs = append(opts.planEnvs, plan...)
		opts.applyEnvs = append(opts.applyEnvs, apply...)
	}
}

type Terraform struct {
	execPath string
	dir      string

	options options
}

func newTerraform(execPath, dir string, opts ...Option) *Terraform {
	opt := options{}
	for _, o := range opts {
		o(&opt)
	}

	return &Terraform{
		execPath: execPath,
		dir:      dir,
		options:  opt,
	}
}

func (t *Terraform) version(ctx context.Context) (string, error) {
	args := []string{"version"}
	cmd := exec.CommandContext(ctx, t.execPath, args...)
	cmd.Dir = t.dir
	cmd.Env = append(os.Environ(), t.options.sharedEnvs...)

	out, err := cmd.CombinedOutput()
	if err != nil {
		return string(out), err
	}

	return strings.TrimSpace(string(out)), nil
}

func (t *Terraform) init(ctx context.Context, w io.Writer) error {
	commonArgs := t.makeCommonCommandArgs()
	args := make([]string, 0, 1+len(commonArgs)+len(t.options.initFlags))
	args = append(args, "init")
	args = append(args, commonArgs...)
	args = append(args, t.options.initFlags...)

	cmd := exec.CommandContext(ctx, t.execPath, args...)
	cmd.Dir = t.dir
	cmd.Stdout = w
	cmd.Stderr = w

	env := append(os.Environ(), t.options.sharedEnvs...)
	env = append(env, t.options.initEnvs...)
	cmd.Env = env

	io.WriteString(w, fmt.Sprintf("terraform %s", strings.Join(args, " ")))
	return cmd.Run()
}

func (t *Terraform) selectWorkspace(ctx context.Context, workspace string) error {
	args := []string{
		"workspace",
		"select",
		workspace,
	}
	cmd := exec.CommandContext(ctx, t.execPath, args...)
	cmd.Dir = t.dir
	cmd.Env = append(os.Environ(), t.options.sharedEnvs...)

	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("failed to select workspace: %s (%w)", string(out), err)
	}

	return nil
}

type PlanResult struct {
	Adds            int
	Changes         int
	Destroys        int
	Imports         int
	HasStateChanges bool

	PlanOutput string
}

func (r PlanResult) NoChanges() bool {
	return r.Adds == 0 && r.Changes == 0 && r.Destroys == 0 && r.Imports == 0 && !r.HasStateChanges
}

// Render returns the changes in the plan as a diff, with the signs at the beginning of the lines:
// first the actions on resources, then the changes to outputs.
func (r PlanResult) Render() (string, error) {
	actions, err := r.resourceActions()
	if err != nil {
		return "", err
	}
	return renderDiff(actions + "\n" + r.outputChanges()), nil
}

// outputChanges returns the part of the plan that lists the changes to outputs.
// It ends before the next line that is not indented.
func (r PlanResult) outputChanges() string {
	loc := planHasOutputsRegex.FindStringIndex(r.PlanOutput)
	if loc == nil {
		return ""
	}
	changes := r.PlanOutput[loc[0]:]
	if end := planUnindentedLineRegex.FindStringIndex(changes[loc[1]-loc[0]:]); end != nil {
		changes = changes[:loc[1]-loc[0]+end[0]]
	}
	return changes
}

// resourceActions returns the part of the plan that lists the actions on resources, up to the line that counts them.
func (r PlanResult) resourceActions() (string, error) {
	_, actions, ok := strings.Cut(r.PlanOutput, "Terraform will perform the following actions:")
	if !ok {
		return "", nil
	}
	loc := planHasChangeRegex.FindStringIndex(actions)
	if loc == nil {
		return "", fmt.Errorf("unable to parse Terraform plan result")
	}
	return actions[:loc[1]], nil
}

func renderDiff(out string) string {
	var rendered strings.Builder
	var curlyBracketStack []rune
	var squareBracketStack []rune
	var text *multilineString

	scanner := bufio.NewScanner(strings.NewReader(out))
	for scanner.Scan() {
		line := scanner.Text()
		if text != nil {
			var end bool
			line, end = text.renderLine(line)
			rendered.WriteString(line)
			rendered.WriteString("\n")
			if end {
				text = nil
			}
			continue
		}
		if len(line) == 0 {
			continue
		}

		r := []rune(line)
		tail := r[len(r)-1]

		// The outermost nest does not have a sign.
		if tail == '{' && len(curlyBracketStack) == 0 {
			// Terraform's outermost block would be resource block.
			for i := range resourceKeywordIndex(r) {
				r[i] = ' '
			}
		}

		// Get head rune without tab and space.
		head, pos := headRuneWithoutWhiteSpace(r)
		if pos < 0 {
			continue
		}

		// Move sign to the beginning.
		if head == '+' || head == '-' || head == '~' {
			r[0], r[pos] = r[pos], r[0]
			pos += 2
		}
		if strings.HasSuffix(line, "<<-EOT") {
			text = &multilineString{sign: r[0], column: pos}
		}

		// Corresponding pairs with corresponding sign.
		if tail == '{' {
			curlyBracketStack = append(curlyBracketStack, r[0])
		}
		if head == '}' {
			r[0] = signMatchBracket(&curlyBracketStack, r[0])
		}
		if tail == '[' {
			squareBracketStack = append(squareBracketStack, r[0])
		}
		if head == ']' {
			r[0] = signMatchBracket(&squareBracketStack, r[0])
		}

		rendered.WriteString(string(r))
		rendered.WriteString("\n")
	}

	return rendered.String()
}

// multilineString is a string that the plan shows on several lines, from <<-EOT to EOT.
// The lines in between are the value itself, which can start with a sign or end with a bracket.
type multilineString struct {
	sign   rune // The sign of the line with <<-EOT.
	column int  // The column where the attribute, output or element starts, and also EOT.
}

// renderLine returns a line of the string with its sign at the beginning, and whether it is the last one.
// When the string is changed, the signs of its lines are two columns to the right of the attribute.
func (s multilineString) renderLine(line string) (string, bool) {
	r := []rune(line)
	if _, pos := headRuneWithoutWhiteSpace(r); pos == s.column && strings.HasPrefix(string(r[pos:]), "EOT") {
		r[0] = s.sign
		return string(r), true
	}

	sign := ' '
	if s.sign == '+' || s.sign == '-' {
		sign = s.sign
	} else if signPos := s.column + 2; len(r) > signPos && (r[signPos] == '+' || r[signPos] == '-') {
		sign, r[signPos] = r[signPos], ' '
	}
	if len(r) == 0 {
		return strings.TrimSpace(string(sign)), false
	}
	r[0] = sign
	return string(r), false
}

// resourceKeywordIndex returns the index of the "resource" keyword that opens a
// resource block, or -1 when the line opens something else, such as a data
// source read during apply, whose type or name may contain "resource", or an
// output with that name.
func resourceKeywordIndex(r []rune) int {
	for i, c := range r {
		if unicode.IsLetter(c) {
			if strings.HasPrefix(string(r[i:]), `resource "`) {
				return i
			}
			return -1
		}
	}
	return -1
}

// Return rune at the top of the stack, or r in case of error.
func signMatchBracket(l *[]rune, r rune) rune {
	list := *l
	if len(list) == 0 {
		return r
	}
	n := len(list) - 1
	v := list[n]
	*l = list[:n]
	return v
}

func headRuneWithoutWhiteSpace(r []rune) (rune, int) {
	for i, ri := range r {
		if ri != '\t' && ri != ' ' {
			return ri, i
		}
	}
	return ' ', -1
}

func GetExitCode(err error) int {
	if err == nil {
		return 0
	}
	if exitErr, ok := err.(*exec.ExitError); ok {
		return exitErr.ExitCode()
	}
	return 1
}

// terraformErrorRegex matches the first line of an error message, which newer versions of Terraform draw in a box.
var terraformErrorRegex = regexp.MustCompile(`(?m)^(?:│ )?Error: `)

// NewCommandError returns an error for a failed Terraform command that also says why it failed.
// The error of the process is only its exit code, and Terraform writes the reason to its output.
func NewCommandError(command string, err error, output string) error {
	err = fmt.Errorf("failed to execute 'terraform %s' (%w)", command, err)

	output = stripAnsiCodes(output)
	loc := terraformErrorRegex.FindStringIndex(output)
	if loc == nil {
		// Don't fall back to the whole output. It begins with the command line, whose flags can contain secrets.
		return err
	}

	var reason strings.Builder
	for line := range strings.Lines(output[loc[0]:]) {
		line = strings.TrimRight(line, " \r\n")
		if line == "╷" || line == "╵" {
			continue
		}
		if boxed, ok := strings.CutPrefix(line, "│"); ok {
			line = strings.TrimPrefix(boxed, " ")
		}
		reason.WriteString(line)
		reason.WriteString("\n")
	}
	return fmt.Errorf("%w\n%s", err, strings.TrimSpace(reason.String()))
}

func (t *Terraform) Plan(ctx context.Context, w io.Writer) (PlanResult, error) {
	commonArgs := t.makeCommonCommandArgs()
	args := make([]string, 0, 3+len(commonArgs)+len(t.options.planFlags))
	args = append(args, "plan", "-lock=false", "-detailed-exitcode")
	args = append(args, commonArgs...)
	args = append(args, t.options.planFlags...)

	var buf bytes.Buffer
	stdout := io.MultiWriter(w, &buf)

	cmd := exec.CommandContext(ctx, t.execPath, args...)
	cmd.Dir = t.dir
	cmd.Stdout = stdout
	cmd.Stderr = stdout

	env := append(os.Environ(), t.options.sharedEnvs...)
	env = append(env, t.options.planEnvs...)
	cmd.Env = env

	io.WriteString(w, fmt.Sprintf("terraform %s", strings.Join(args, " ")))
	err := cmd.Run()
	switch GetExitCode(err) {
	case 0:
		return PlanResult{}, nil
	case 2:
		return parsePlanResult(buf.String(), !t.options.noColor)
	default:
		return PlanResult{}, err
	}
}

func (t *Terraform) makeCommonCommandArgs() (args []string) {
	if t.options.noColor {
		args = append(args, "-no-color")
	}
	for _, v := range t.options.vars {
		args = append(args, fmt.Sprintf("-var=%s", v))
	}
	for _, f := range t.options.varFiles {
		args = append(args, fmt.Sprintf("-var-file=%s", f))
	}
	args = append(args, t.options.sharedFlags...)
	return
}

var (
	// Import block was introduced from Terraform v1.5.0.
	// Keep this regex for backward compatibility.
	planHasChangeRegex  = regexp.MustCompile(`(?m)^Plan:(?: (\d+) to import,)?? (\d+) to add, (\d+) to change, (\d+) to destroy\.$`)
	planHasOutputsRegex = regexp.MustCompile(`(?m)^Changes to Outputs:$`)

	planUnindentedLineRegex = regexp.MustCompile(`(?m)^\S`)
)

// Borrowed from https://github.com/acarl005/stripansi
const ansi = "[\u001B\u009B][[\\]()#;?]*(?:(?:(?:[a-zA-Z\\d]*(?:;[a-zA-Z\\d]*)*)?\u0007)|(?:(?:\\d{1,4}(?:;\\d{0,4})*)?[\\dA-PRZcf-ntqry=><~]))"

var ansiRegex = regexp.MustCompile(ansi)

func stripAnsiCodes(str string) string {
	return ansiRegex.ReplaceAllString(str, "")
}

func parsePlanResult(out string, ansiIncluded bool) (PlanResult, error) {
	parseNums := func(vals ...string) (imports, adds, changes, destroys int, err error) {
		impt := vals[0]
		add := vals[1]
		change := vals[2]
		destroy := vals[3]

		if impt != "" {
			imports, err = strconv.Atoi(impt)
			if err != nil {
				return
			}
		}

		adds, err = strconv.Atoi(add)
		if err != nil {
			return
		}
		changes, err = strconv.Atoi(change)
		if err != nil {
			return
		}
		destroys, err = strconv.Atoi(destroy)
		if err != nil {
			return
		}
		return
	}

	if ansiIncluded {
		out = stripAnsiCodes(out)
	}

	if s := planHasChangeRegex.FindStringSubmatch(out); len(s) == 5 {
		imports, adds, changes, destroys, err := parseNums(s[1:]...)
		if err == nil {
			return PlanResult{
				Adds:            adds,
				Changes:         changes,
				Destroys:        destroys,
				Imports:         imports,
				HasStateChanges: true,
				PlanOutput:      out,
			}, nil
		}
	}
	if planHasOutputsRegex.MatchString(out) {
		return PlanResult{HasStateChanges: true, PlanOutput: out}, nil
	}

	return PlanResult{}, fmt.Errorf("unable to parse plan output")
}

func (t *Terraform) Apply(ctx context.Context, w io.Writer) error {
	commonArgs := t.makeCommonCommandArgs()
	args := make([]string, 0, 3+len(commonArgs)+len(t.options.applyFlags))
	args = append(args, "apply", "-auto-approve", "-input=false")
	args = append(args, commonArgs...)
	args = append(args, t.options.applyFlags...)

	cmd := exec.CommandContext(ctx, t.execPath, args...)
	cmd.Dir = t.dir
	cmd.Stdout = w
	cmd.Stderr = w
	// Killing terraform in the middle of an apply leaves the state lock held on
	// remote backends and drops the resources it had not yet saved to the state,
	// so interrupt it instead when ctx is cancelled.
	cmd.Cancel = func() error {
		return cmd.Process.Signal(os.Interrupt)
	}
	cmd.WaitDelay = applyInterruptGracePeriod

	env := append(os.Environ(), t.options.sharedEnvs...)
	env = append(env, t.options.applyEnvs...)
	cmd.Env = env

	io.WriteString(w, fmt.Sprintf("terraform %s", strings.Join(args, " ")))
	return cmd.Run()
}
