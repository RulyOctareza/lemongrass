// SPDX-License-Identifier: MPL-2.0
// Copyright (C) 2026 The Lemongrass Authors

package main

import (
	"fmt"
	"os"

	"github.com/faizalv/lemongrass/cmd/lgrass/version"
	"github.com/faizalv/lemongrass/internal/hook"
)

// Set by the Electron app on each agent tab it spawns, so the id is inherited by everything the tab runs.
const tabIDEnv = "LGRASS_TAB_ID"

func main() {
	os.Args = programArgs()
	if len(os.Args) < 2 {
		usage()
		os.Exit(1)
	}
	switch os.Args[1] {
	case "version":
		fmt.Println(version.Version)
	case "--help", "-h", "help":
		usage()
	case "vault":
		cmdVault(os.Args[2:])
	case "agent":
		cmdAgent(os.Args[2:])
	case "node":
		cmdNode(os.Args[2:])
	case "tabs":
		cmdTabs(os.Args[2:])
	case "project":
		cmdProject(os.Args[2:])
	case "accounts":
		cmdAccounts(os.Args[2:])
	case "trust":
		cmdTrust(os.Args[2:])
	case "nudge":
		cmdNudge(os.Args[2:])
	case "migrate":
		cmdMigrate(os.Args[2:])
	case "branch":
		cmdBranch(os.Args[2:])
	case "statusline":
		cmdStatusline(os.Args[2:])
	case "title":
		cmdTitle(os.Args[2:])
	case "statusline-chain":
		cmdStatusLineChain(os.Args[2:])
	case "usage":
		cmdUsage(os.Args[2:])
	case "behavior":
		cmdBehavior(os.Args[2:])
	case "deps":
		cmdDeps(os.Args[2:])
	case "ssh":
		cmdSSH(os.Args[2:])
	case "hook":
		hook.Run(os.Args[2:], os.Getenv(tabIDEnv))
	default:
		fmt.Fprintf(os.Stderr, "unknown command: %s\n", os.Args[1])
		usage()
		os.Exit(1)
	}
}

func usage() {
	fmt.Print(`lgrassd -- lemongrass's app-invoked binary

COMMANDS
  vault run                         Starts the credential-vault daemon, listening on a unix socket
                                     under ~/.lemongrass
  agent run                         Starts the gatekeeper agent daemon, listening on a unix socket
                                     under ~/.lemongrass; maps short channel ids to real vault
                                     channels and forwards queries to a running vault daemon; also
                                     keeps the private history of every registered project's biblio
  node run                          Starts the node daemon, which serves granted books and tasks
                                     read-only over a tunnel while node.json says it is open
  tabs list                         Tab id to session id map for the project at the working directory, as JSON
  tabs register <tab-id> <vendor>   Records the agent vendor a tab runs
  tabs title <tab-id> <title>       Records the shell title a tab currently shows
  tabs clear                        Drops every registered tab of the project, keeping their saved sessions
  tabs forget <tab-id>              Drops a closed tab's records
  tabs interrupted <tab-id>         Marks a busy tab idle after the human interrupted its turn
  project purge <project-id>        Deletes a deleted project's session store rows and biblio history;
                                     refuses a project not marked deleted
  accounts list                     The Claude accounts beside the primary, as JSON
  accounts add <name>               Creates ~/.claude-<name>, links the shared folders and registers the hooks
  accounts remove <name>            Deletes ~/.claude-<name> and forgets the account
  trust <path> [--target <t>]       Marks a project trusted for Claude and Codex; t is primary, codex or an account name
  nudge <tab-id>                    Prints the tab's owed nudge and marks it typed
  migrate                           Brings the session store up to its current schema version
  branch changed <from> <to> <carry>
                                    Tells the project's recently active agent tabs the git branch
                                     moved; carry is none, carried or conflict
  hook <event>                      Invoked by Claude Code's and Codex's own hook systems, reads hook JSON off stdin
  statusline --account <name>       Claude Code's statusLine command: records rate_limits for the account and
                                     runs the human's own statusline command with the same stdin
  title --vendor agy                Antigravity's title command: prints conversation_title from stdin JSON
  statusline-chain [on|off]         Prints whether the statusline is chained and each account's own command;
                                     on and off flip the human's switch, which lgrassconf applies
  usage                             Prints the last known rate-limit usage of every Claude account and of
                                     Codex as JSON
  usage context                     Prints each Claude tab's context window use by tab id, and the directory
                                     the records live in, as JSON
  behavior [on|off|clear]           Prints whether the behavior log is on and since when; on and off flip it,
                                     clear removes every recorded row and keeps the switch and the key
  behavior summary [--project <id>] Prints the behavior log's figures as JSON: refusals and what followed
                                     them, asks, token cost and cold-cache prompts, per vendor and model
  deps check --json [--fresh]       Checks the tools lemongrass needs from the OS and prints each one's path,
                                     version, origin and install offer as JSON; --fresh ignores the cache
  ssh keygen <path> [--comment <c>] Writes a new ed25519 key pair at path and path.pub, never replacing a
                                     file; the passphrase, if any, is read from stdin
  ssh session <alias> --control-path <p> [--sudo]
                                    Serves an SSH tab's file browser over SFTP through the ControlMaster
                                     at p, one JSON request or reply per line on stdin and stdout;
                                     --sudo runs the remote sftp-server as root through sudo -n

  version                           Print version
`)
}
