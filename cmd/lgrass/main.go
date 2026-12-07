// SPDX-License-Identifier: MPL-2.0
// Copyright (C) 2026 The Lemongrass Authors

package main

import (
	"fmt"
	"os"

	"github.com/faizalv/lemongrass/cmd/lgrass/version"
)

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(1)
	}

	tabID = os.Getenv(tabIDEnv)

	switch os.Args[1] {
	case "version":
		fmt.Println(version.Version)
	case "--help", "-h", "help":
		usage()
	case "thread":
		cmdThread(os.Args[2:])
	case "workgroup":
		cmdWorkgroup(os.Args[2:])
	case "session":
		cmdSession(os.Args[2:])
	case "db":
		cmdDb(os.Args[2:])
	case "rester":
		cmdRester(os.Args[2:])
	case "berries":
		cmdBerries(os.Args[2:])
	case "tips":
		cmdTips(os.Args[2:])
	case "sign":
		cmdSign(os.Args[2:])
	case "replay":
		cmdReplay(os.Args[2:])
	case "how":
		cmdHow(os.Args[2:])
	case "biblio":
		cmdBiblio(os.Args[2:])
	case "toolbox":
		cmdToolbox(os.Args[2:])
	case "project":
		cmdProject(os.Args[2:])
	case "device":
		cmdDevice(os.Args[2:])
	case "flutter":
		cmdFlutter(os.Args[2:])
	case "git":
		cmdGit(os.Args[2:])
	case "ask":
		cmdAsk(os.Args[2:])
	default:
		fmt.Fprintf(os.Stderr, "unknown command: %s\n", os.Args[1])
		usage()
		os.Exit(1)
	}
}

func usage() {
	fmt.Print(`lgrass -- lemongrass's agent-invoked CLI

COMMANDS
  thread create "<title>" "<content>"
                                     Opens a thread with content as its first message and prints its id;
                                     content may be - for stdin or --file <path>; a message over 2000 characters
                                     is saved to a file and posted as a short header with its path
  thread post <thread-id> "<content>"
                                     Adds a message; !>>tab-id<<! in content mentions a tab by id or by
                                     a unique prefix of at least 8 characters
  thread read <thread-id> [--all] [--before <message-id>] [--limit N]
                                     Reads a thread newest first, 10 messages a page; a lemongrass
                                     tab sees every message it has not read, up to 50, unless --all
                                     or --limit is given
  thread list [--limit N]           Threads in this project, most recently active first

  workgroup create <path-to-config>
                                     Declares a workgroup from a YAML or JSON config and asks the human to approve it in the
                                     lemongrass app; approved thinkers open as tabs next to this one, and this tab is the leader
  workgroup add <path-to-config>   Leader only: proposes more thinkers for this tab's live workgroup from a config that lists
                                     only thinkers; once the human approves they open as tabs and join the group thread
  workgroup join --token <token> [--json]
                                     Run by the lemongrass app when the human adds an open tab to a live workgroup as a
                                     collaborator; the token comes only from the human's approval in the app
  workgroup disband <id>            Ends a workgroup; only its leader may. Tabs stay open and the thread stays readable
  workgroup thread [--all] [--before <message-id>] [--limit N]
                                     Reads this tab's workgroup thread, post to it with thread post
  workgroup list [--json]           Live workgroups in this project with their members and tab ids; needs no tab

  tips add "<message>"              Add a project-local custom tip, surfaced alongside the
                                     built-in ones on the periodic PostToolUse nudge
  tips list                         List this project's custom tips, with their ids
  tips remove <id>                  Remove a custom tip by id

  sign [--session-id <id>] <word>   Signs a word a deny message names for the current
                                     session until its TTL expires, and prints the word's pledge;
                                     an unregistered word is rejected

  replay [--session-id <id>] <held-call-id>
                                     Runs a call a deny message held instead of resending it, after
                                     every gate checks it again; a held call runs once and expires

  how [<domain> [<action> ...]]     Prints only the instructions for the step at hand; with no action it lists
                                     what exists. how task close <slug> picks the light or full close from
                                     the task's handover, child tasks and PRD size

  biblio init                       Sets up biblio/ in this project: its five folders, empty index files, and
                                     biblio/ in .gitignore; an existing file is never changed
  biblio log [<path>] [--limit N]   Changes recorded in this project's biblio history, newest first, 20 by default:
                                     id, time, sessions that wrote them, paths. A path is a file or folder relative
                                     to biblio and is followed back across moves such as archiving
  biblio show <rev> <path>          Prints a file as it was at a change id from biblio log, using the path it had then

  toolbox list                      Lists the items in biblio/toolbox/: each folder's slug with the first line of
                                     its about.md, and the count against the limit of 40

  project                           The linked sibling projects, which one is where every tab starts, and which
                                     one you and the human are on
  project switch <name>             Works on a linked project: biblio, how and toolbox then act on it; prints
                                     its briefing
  project sibling <name>            Prints a linked project's briefing without switching

  ask <path-to-ask.yaml>            Asks the human for a db channel, a rester channel or a command run, from a YAML file
                                     with type and its fields (lgrass how ask request explains it); waits up to 30 minutes and prints
                                     the answer. Exit 0 answered, 2 declined or expired, 3 no answer yet
  ask show <ask-id>                 Prints an ask's answer once it arrives, after the wait ended or the hook filed it

  session list                      Other tabs open in this project, with short tab id, vendor and shell title
  session tabs list                 Tab id to session id map for this project, as JSON

  db <short-id> --sql "<statement>" [--dry-run|--commit]
                                     Model-facing: runs a statement against the database a channel
                                     grants access to, through the running agent and vault daemons.
                                     A read (SELECT/SHOW/DESCRIBE/EXPLAIN) runs immediately; a write
                                     (INSERT/UPDATE/DELETE) requires exactly one of --dry-run
                                     (rolled back, reports the row count) or --commit (persists)

  rester <short-id> info            Model-facing: prints a channel's rester, environment, type, base URL,
                                     expiry, allowed methods and users
  rester <short-id> users           Model-facing: prints a channel's users with their tags
  rester <short-id> <get|post|put|patch|delete|head|options> <path> [--user <name>] [--body '<json>']
                                     Model-facing: proxies one HTTP call through the channel's
                                     rester as user, through the running agent and vault daemons

  berries <map|seeds|run|stains|stain|replay> ...
                                     Model-facing: tests the project's api for access-control holes by replaying
                                     recorded lgrass rester calls as the channel's other users and judging each
                                     answer against .berries/map.yaml; lgrass berries alone prints each command

  device [--device <serial>] <list|screenshot|tree|tap|swipe|type|key|logs> ...
                                     Drives a connected Android phone over adb; lgrass device alone
                                     prints each command. tap --text "<label>" finds the element in the
                                     accessibility tree, which a Flutter app fills from its semantics

  flutter <run|status|reload|restart|stop|test|report|http> ...
                                     Runs a Flutter project's app on the phone and its tests, from inside
                                     the project; lgrass flutter alone prints each command

  git conflict show                 Model-facing, for the tab the human handed a conflict to: the operation,
                                     refs, each file's numbered blocks, the human's verdicts, both sides' intent
  git conflict decide <path> <N> "<why>"
                                     Reports block N, after writing its resolution into the working file
  git conflict ask <path> <N> "<question>" --option "<a>" ...
                                     Asks the human about block N, left with its markers
  git conflict submit               Ends the round; the human reviews the decisions and answers the questions
  git conflict status [--json]      The project's open conflict thread and the tab it is handed to

  version                           Print version
`)
}
