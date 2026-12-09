// SPDX-License-Identifier: MPL-2.0
// Copyright (C) 2026 The Lemongrass Authors

package hook

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/faizalv/lemongrass/internal/guard"
	"github.com/faizalv/lemongrass/internal/vault"
)

func TestBashLeadingCd(t *testing.T) {
	cases := []struct {
		name    string
		command string
		targets []string
		rest    string
	}{
		{"one cd", "cd /work/site && pnpm add -D @types/node", []string{"/work/site"}, "pnpm add -D @types/node"},
		{"two cds", "cd /work && cd site && npm i x", []string{"/work", "site"}, "npm i x"},
		{"quoting kept", `cd "/work/my site" && git commit -m "fix: a (1)" > log.txt`, []string{"/work/my site"}, `git commit -m "fix: a (1)" > log.txt`},
		{"home", "cd ~/site && npm i x", []string{"~/site"}, "npm i x"},
		{"rest still a chain", "cd /work && npm ci && npm i x", nil, ""},
		{"semicolon", "cd /work; npm i x", nil, ""},
		{"or", "cd /work || npm i x", nil, ""},
		{"no cd", "npm ci && npm i x", nil, ""},
		{"cd flag", "cd -P /work && npm i x", nil, ""},
		{"cd dash", "cd - && npm i x", nil, ""},
		{"bare cd", "cd && npm i x", nil, ""},
		{"variable", "cd $DIR && npm i x", nil, ""},
		{"quoted tilde", `cd "~/site" && npm i x`, nil, ""},
		{"redirected cd", "cd /work 2>/dev/null && npm i x", nil, ""},
		{"lone command", "npm i x", nil, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			targets, rest, ok := bashLeadingCd(tc.command)
			if tc.targets == nil {
				if ok {
					t.Fatalf("bashLeadingCd(%q) = %v, %q, want no split", tc.command, targets, rest)
				}
				return
			}
			if !ok || !reflect.DeepEqual(targets, tc.targets) || rest != tc.rest {
				t.Fatalf("bashLeadingCd(%q) = %v, %q, %v, want %v, %q", tc.command, targets, rest, ok, tc.targets, tc.rest)
			}
		})
	}
}

func TestPowerShellLeadingCd(t *testing.T) {
	cases := []struct {
		name    string
		command string
		targets []string
		rest    string
	}{
		{"semicolon", "cd C:/work/site; pnpm add -D @types/node", []string{"C:/work/site"}, "pnpm add -D @types/node"},
		{"and chain", "Set-Location 'C:/work site' && npm i x", []string{"C:/work site"}, "npm i x"},
		{"path parameter", "Set-Location -Path C:/work; npm i x", []string{"C:/work"}, "npm i x"},
		{"literal path wildcard", "sl -LiteralPath 'C:/w[1]'; npm i x", []string{"C:/w[1]"}, "npm i x"},
		{"two cds", "cd C:/work; cd site; npm i x", []string{"C:/work", "site"}, "npm i x"},
		{"wildcard path", "cd C:/w*; npm i x", nil, ""},
		{"ambiguous prefix", "cd -P C:/work; npm i x", nil, ""},
		{"variable", "cd $dir; npm i x", nil, ""},
		{"or chain", "cd C:/work || npm i x", nil, ""},
		{"not a cd first", "npm ci; npm i x", nil, ""},
		{"lone command", "npm i x", nil, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			targets, rest, ok := powerShellLeadingCd(tc.command)
			if tc.targets == nil {
				if ok {
					t.Fatalf("powerShellLeadingCd(%q) = %v, %q, want no split", tc.command, targets, rest)
				}
				return
			}
			if !ok || !reflect.DeepEqual(targets, tc.targets) || rest != tc.rest {
				t.Fatalf("powerShellLeadingCd(%q) = %v, %q, %v, want %v, %q", tc.command, targets, rest, ok, tc.targets, tc.rest)
			}
		})
	}
}

func TestAskWorkdirNeedsAnExistingDirectory(t *testing.T) {
	cwd := t.TempDir()
	sibling := t.TempDir()
	if err := os.Mkdir(filepath.Join(sibling, "web"), 0o755); err != nil {
		t.Fatal(err)
	}
	rest, dir, ok := askWorkdir("cd "+sibling+" && cd web && npm i x", vault.AskShellBash, cwd)
	if !ok || rest != "npm i x" || dir != guard.ResolvePath(filepath.Join(sibling, "web"), cwd, "") {
		t.Fatalf("askWorkdir = %q, %q, %v", rest, dir, ok)
	}
	if _, _, ok := askWorkdir("cd "+filepath.Join(sibling, "absent")+" && npm i x", vault.AskShellBash, cwd); ok {
		t.Fatal("a missing directory was taken")
	}
}

// A held call that cds into a sibling files the command alone, in the sibling, and the same command for another
// directory files its own ask.
func TestLeadingCdBecomesTheAskCwd(t *testing.T) {
	client := startVault(t)
	if err := client.SetPassphrase("pw"); err != nil {
		t.Fatal(err)
	}
	sibling := t.TempDir()
	command := "cd " + sibling + " && git commit -m wip"
	payload := bashEvent(t, "tab-1", command)
	verdict := verdictFor(t, payload, command)
	if verdict.Mode == guard.ModeDeny {
		t.Fatalf("expected an ask-mode verdict, got %+v", verdict)
	}
	msg := dangerMessageWith(client.SocketPath, payload, verdict)
	if !strings.Contains(msg, "sent the user ask") {
		t.Fatalf("message = %q", msg)
	}
	lone := bashEvent(t, "tab-1", "git commit -m wip")
	dangerMessageWith(client.SocketPath, lone, verdictFor(t, lone, "git commit -m wip"))
	asks, err := client.ListAsks("pw")
	if err != nil || len(asks) != 2 {
		t.Fatalf("ListAsks = %+v, %v, want two asks", asks, err)
	}
	cwds := map[string]bool{}
	for _, a := range asks {
		if a.Command != "git commit -m wip" {
			t.Fatalf("filed command = %q", a.Command)
		}
		cwds[a.Cwd] = true
	}
	if !cwds[guard.ResolvePath(sibling, payload.Cwd, "")] || !cwds[lone.Cwd] {
		t.Fatalf("ask cwds = %v, want %s and %s", cwds, sibling, lone.Cwd)
	}
}
