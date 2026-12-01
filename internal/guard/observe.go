// SPDX-License-Identifier: MPL-2.0
// Copyright (C) 2026 The Lemongrass Authors

package guard

import (
	"os"
	"path/filepath"
	"strings"
)

// Observation is what the guard can tell about a call apart from its verdict: what runs, what it names, and what
// the guard could not see into. The behavior log records it, so it reads the same parse Decide judges.
type Observation struct {
	// Binaries are the command names in call order, each once; a name built from a variable is left out.
	Binaries []string
	// Lgrass is the subcommand of the first lgrass call, such as ask or how.
	Lgrass string
	// Targets are the literal places the call names, resolved against its cwd: tool paths, path-like arguments,
	// bare arguments that exist in the cwd, and redirects. The cwd itself is not a target.
	Targets     []string
	Unparseable bool
	// Indirect is a call whose arguments or directory come from xargs, find -exec or env --chdir at run time.
	Indirect bool
	// InlineCode is code handed to an interpreter on the command line or on stdin.
	InlineCode bool
	ScriptFile bool
	// DynamicCommand is a command name built from a variable or substitution.
	DynamicCommand bool
	// DynamicTarget is a destructive call whose target is built from a variable, as the dynamic-target rule reads it.
	DynamicTarget bool
	OpaqueShell   bool
}

const opaqueShellRule = "opaque-shell"

// Target classes, from the most specific: inside the launch project's biblio, inside the launch project, under the
// temp directory, under the home, anywhere else.
const (
	TargetBiblio  = "biblio"
	TargetProject = "project"
	TargetTemp    = "temp"
	TargetHome    = "home"
	TargetSystem  = "system"
)

func Observe(in Input) Observation {
	home := ResolveDir(in.Home)
	cwd := ""
	if in.Cwd != "" {
		cwd = resolveFully(in.Cwd)
	}
	var o Observation
	seen := map[string]bool{}
	addTarget := func(p string) {
		if p == "" || p == cwd {
			return
		}
		if !seen[p] {
			seen[p] = true
			o.Targets = append(o.Targets, p)
		}
	}
	for _, p := range in.Paths {
		addTarget(ResolvePath(p, cwd, home))
	}
	var script shellScript
	var err error
	switch in.Tool {
	case "Bash":
		script, err = parseShell(in.Command)
	case "PowerShell":
		err = script.addPowerShell(in.Command, 0)
	default:
		return o
	}
	if strings.TrimSpace(in.Command) == "" {
		return o
	}
	if err != nil {
		o.Unparseable = true
		return o
	}
	env := matchEnv{Home: in.Home, Cwd: in.Cwd, ProjectRoot: in.ProjectRoot}
	for _, v := range script.Refusals {
		o.OpaqueShell = o.OpaqueShell || v.RuleID == opaqueShellRule
	}
	// Code handed to an interpreter as an argument is a program, not a place, even when it holds a slash.
	code := map[string]bool{}
	for _, p := range script.Programs {
		if p.Code != "" {
			code[p.Code] = true
		}
	}
	named := map[string]bool{}
	for _, call := range script.Calls {
		if call.Dynamic {
			o.DynamicCommand = true
			continue
		}
		if !named[call.Name] {
			named[call.Name] = true
			o.Binaries = append(o.Binaries, call.Name)
		}
		if call.Name == "lgrass" && o.Lgrass == "" && len(call.Args) > 0 && !dynamicAt(call.ArgDynamic, 0) {
			o.Lgrass = call.Args[0]
		}
		o.Indirect = o.Indirect || call.Indirect
		if _, ok := dynamicTarget(call); ok {
			o.DynamicTarget = true
		}
		for _, v := range matchCall(call, env) {
			o.OpaqueShell = o.OpaqueShell || v.RuleID == opaqueShellRule
		}
		for i, arg := range call.Args {
			if dynamicAt(call.ArgDynamic, i) || strings.HasPrefix(arg, "-") || code[arg] || !literalTarget(arg) {
				continue
			}
			if pathLike(arg) || existsIn(cwd, arg) {
				addTarget(ResolvePath(arg, cwd, home))
			}
		}
	}
	for _, r := range script.Redirects {
		if literalTarget(r.Path) {
			addTarget(ResolvePath(r.Path, cwd, home))
		}
	}
	for _, p := range script.Programs {
		if p.File != "" {
			o.ScriptFile = true
		} else if p.Code != "" {
			o.InlineCode = true
		}
	}
	return o
}

// existsIn reports a bare argument that names an entry of the cwd, such as the notes.md in rm notes.md, so a word
// that only happens to be an argument is not taken for a place.
func existsIn(cwd, arg string) bool {
	if cwd == "" || arg == "" {
		return false
	}
	_, err := os.Lstat(filepath.Join(cwd, arg))
	return err == nil
}

// TargetClass places a resolved target relative to the launch project, the temp directory and the home. When the
// temp directory and the home nest, the deeper one names the target.
func TargetClass(target, projectRoot, home string) string {
	root := ResolveDir(projectRoot)
	switch {
	case root != "" && withinOrEqual(target, filepath.Join(root, "biblio")):
		return TargetBiblio
	case root != "" && withinOrEqual(target, root):
		return TargetProject
	}
	temp := ResolveDir(os.TempDir())
	home = ResolveDir(home)
	inTemp := temp != "" && withinOrEqual(target, temp)
	inHome := home != "" && withinOrEqual(target, home)
	switch {
	case inTemp && inHome && len(home) > len(temp), inHome && !inTemp:
		return TargetHome
	case inTemp:
		return TargetTemp
	}
	return TargetSystem
}
