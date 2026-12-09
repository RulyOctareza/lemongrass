// SPDX-License-Identifier: MPL-2.0
// Copyright (C) 2026 The Lemongrass Authors

package hook

import (
	"os"
	"strings"

	"mvdan.cc/sh/v3/syntax"

	"github.com/faizalv/lemongrass/internal/guard"
	"github.com/faizalv/lemongrass/internal/psparse"
	"github.com/faizalv/lemongrass/internal/vault"
)

// A Claude tab reaches a sibling project only through a cd in the same call, since its shell cwd does not carry
// outside the session's directories. A held call written that way would be refused as several commands, and the
// lone retry would run where the tab started, so the leading directory change becomes the ask's cwd instead and
// the human approves only the command after it.

// askWorkdir splits leading directory changes off command: `cd <dir> &&` in bash, Set-Location followed by ; or
// && in PowerShell. It returns the rest and the directory it runs in, resolved from cwd. ok is false when command
// has no such prefix, a target is not one literal path, or the directory does not exist, so the call is judged
// whole as before.
func askWorkdir(command, shell, cwd string) (rest, dir string, ok bool) {
	var targets []string
	if shell == vault.AskShellPowerShell {
		targets, rest, ok = powerShellLeadingCd(command)
	} else {
		targets, rest, ok = bashLeadingCd(command)
	}
	if !ok || cwd == "" || strings.TrimSpace(rest) == "" {
		return "", "", false
	}
	home, _ := os.UserHomeDir()
	dir = cwd
	for _, target := range targets {
		dir = guard.ResolvePath(target, dir, home)
	}
	if info, err := os.Stat(dir); err != nil || !info.IsDir() {
		return "", "", false
	}
	return rest, dir, true
}

// bashLeadingCd reads `cd a && cd b && rest`: the cd targets in order and the text of rest as written.
func bashLeadingCd(command string) (targets []string, rest string, ok bool) {
	file, err := syntax.NewParser().Parse(strings.NewReader(command), "")
	if err != nil || len(file.Stmts) != 1 {
		return nil, "", false
	}
	chain := andChain(file.Stmts[0])
	if len(chain) < 2 {
		return nil, "", false
	}
	for _, stmt := range chain[:len(chain)-1] {
		target, isCd := bashCdTarget(stmt)
		if !isCd {
			return nil, "", false
		}
		targets = append(targets, target)
	}
	last := chain[len(chain)-1]
	return targets, command[last.Pos().Offset():last.End().Offset()], true
}

// andChain flattens a && b && c, which the parser nests to the left, into its statements; nil when the statement
// holds any other operator or is itself negated, redirected or sent to the background.
func andChain(stmt *syntax.Stmt) []*syntax.Stmt {
	bin, ok := stmt.Cmd.(*syntax.BinaryCmd)
	if !ok {
		return []*syntax.Stmt{stmt}
	}
	if bin.Op != syntax.AndStmt || stmt.Negated || stmt.Background || stmt.Coprocess || len(stmt.Redirs) > 0 {
		return nil
	}
	left := andChain(bin.X)
	if left == nil {
		return nil
	}
	return append(left, bin.Y)
}

// bashCdTarget is the directory of a plain `cd <dir>` with one literal argument. A quoted ~ stays literal in bash,
// so a target starting with one is taken only when the tilde is unquoted.
func bashCdTarget(stmt *syntax.Stmt) (string, bool) {
	call, ok := stmt.Cmd.(*syntax.CallExpr)
	if !ok || stmt.Negated || stmt.Background || stmt.Coprocess || len(stmt.Redirs) > 0 || len(call.Assigns) > 0 || len(call.Args) != 2 {
		return "", false
	}
	if name, literal := literalWord(call.Args[0]); !literal || name != "cd" {
		return "", false
	}
	target, literal := literalWord(call.Args[1])
	if !literal || target == "" || strings.HasPrefix(target, "-") {
		return "", false
	}
	if strings.HasPrefix(target, "~") {
		if _, unquoted := call.Args[1].Parts[0].(*syntax.Lit); !unquoted {
			return "", false
		}
	}
	return target, true
}

// powerShellLeadingCd reads `cd a; cd b; rest` or `cd a && rest`: the Set-Location targets in order and the text of
// rest as written.
func powerShellLeadingCd(command string) (targets []string, rest string, ok bool) {
	res, err := psparse.Parse(command, psparse.DefaultLimits)
	if err != nil || res.Ast.EndBlock == nil || len(res.Ast.EndBlock.Traps) > 0 {
		return nil, "", false
	}
	statements := res.Ast.EndBlock.Statements
	var parts []psparse.StatementAst
	switch {
	case len(statements) > 1:
		parts = statements
	case len(statements) == 1:
		chain, isChain := statements[0].(*psparse.PipelineChainAst)
		if !isChain || !andPipelines(chain, &parts) {
			return nil, "", false
		}
	default:
		return nil, "", false
	}
	for _, statement := range parts[:len(parts)-1] {
		target, isCd := powerShellCdTarget(statement)
		if !isCd {
			return nil, "", false
		}
		targets = append(targets, target)
	}
	return targets, res.Text(parts[len(parts)-1].Extent()), true
}

// andPipelines flattens a pwsh 7 chain joined only by && into its pipelines, in order.
func andPipelines(chain psparse.ChainableAst, out *[]psparse.StatementAst) bool {
	switch c := chain.(type) {
	case *psparse.PipelineChainAst:
		if c.Operator != psparse.AndAnd || c.Background || !andPipelines(c.LhsPipelineChain, out) {
			return false
		}
		*out = append(*out, c.RhsPipeline)
		return true
	case *psparse.PipelineAst:
		*out = append(*out, c)
		return true
	}
	return false
}

var powerShellCdNames = map[string]bool{"cd": true, "sl": true, "set-location": true}

// powerShellCdTarget is the path of a plain Set-Location with one constant path, positional or under -Path or
// -LiteralPath. -Path expands wildcards, so a wildcard target is taken only under -LiteralPath.
func powerShellCdTarget(statement psparse.StatementAst) (string, bool) {
	pipeline, ok := statement.(*psparse.PipelineAst)
	if !ok || pipeline.Background || len(pipeline.PipelineElements) != 1 {
		return "", false
	}
	cmd, ok := pipeline.PipelineElements[0].(*psparse.CommandAst)
	if !ok || cmd.InvocationOperator != psparse.Unknown || len(cmd.Redirections) > 0 {
		return "", false
	}
	if name, named := cmd.GetCommandName(); !named || !powerShellCdNames[strings.ToLower(name)] {
		return "", false
	}
	args := cmd.CommandElements[1:]
	literalPath := false
	var value psparse.Ast
	switch len(args) {
	case 1:
		if param, isParam := args[0].(*psparse.CommandParameterAst); isParam {
			literalPath, ok = powerShellPathParameter(param.ParameterName)
			if !ok || param.Argument == nil {
				return "", false
			}
			value = param.Argument
		} else {
			value = args[0]
		}
	case 2:
		param, isParam := args[0].(*psparse.CommandParameterAst)
		if !isParam || param.Argument != nil {
			return "", false
		}
		if literalPath, ok = powerShellPathParameter(param.ParameterName); !ok {
			return "", false
		}
		value = args[1]
	default:
		return "", false
	}
	constant, ok := value.(*psparse.StringConstantExpressionAst)
	if !ok || constant.Value == "" || strings.HasPrefix(constant.Value, "-") {
		return "", false
	}
	if !literalPath && strings.ContainsAny(constant.Value, "*?[") {
		return "", false
	}
	return constant.Value, true
}

// powerShellPathParameter reports whether name binds to Set-Location's -Path or -LiteralPath, and which. Prefixes
// count as PowerShell binds them: -P and -Pa are ambiguous with -PassThru, -L is unique to -LiteralPath.
func powerShellPathParameter(name string) (literal, ok bool) {
	lower := strings.ToLower(name)
	switch {
	case lower == "lp" || lower == "pspath" || (lower != "" && strings.HasPrefix("literalpath", lower)):
		return true, true
	case len(lower) >= 3 && strings.HasPrefix("path", lower):
		return false, true
	}
	return false, false
}
