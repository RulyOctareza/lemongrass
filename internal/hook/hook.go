// SPDX-License-Identifier: MPL-2.0
// Copyright (C) 2026 The Lemongrass Authors

package hook

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/faizalv/lemongrass/internal/project"
	"github.com/faizalv/lemongrass/internal/session"
	"github.com/faizalv/lemongrass/internal/workgroup"
)

const (
	collisionWindow = 15 * time.Minute
	idleThreshold   = 5 * time.Minute
	nudgeThreshold  = 8 // tool calls between periodic nudges
	lawsInPromptEnv = "LGRASS_LAWS_IN_PROMPT"
)

// The full hook JSON carries more fields depending on hook_event_name; this is only the subset lgrass reads.
type hookEvent struct {
	SessionID        string          `json:"session_id"`
	TranscriptPath   string          `json:"transcript_path"`
	Cwd              string          `json:"cwd"`
	ProjectDir       string          `json:"-"`
	ToolName         string          `json:"tool_name"`
	ToolInput        json.RawMessage `json:"tool_input"`
	ToolUseID        string          `json:"tool_use_id"`
	SessionSource    string          `json:"source"`
	NotificationType string          `json:"notification_type"`
	Message          string          `json:"message"`
	Prompt           string          `json:"prompt"`
	Model            string          `json:"model"`
	TabID            string
	// Vendor is the agent that sent the payload, from hookVendor.
	Vendor               string
	EnforceBibliothek    bool
	Raw                  []byte `json:"-"`
	PreserveSessionState bool
	Continuation         bool
}

type fileToolInput struct {
	FilePath string `json:"file_path"`
}

type patchToolInput struct {
	Command string `json:"command"`
}

// Every failure here fails soft so a hook-side problem never breaks the agent's own hook chain.
func Run(args []string, tabID string) {
	if len(args) < 1 {
		fmt.Fprintln(os.Stderr, "usage: lgrassd hook <SessionStart|SessionEnd|PreToolUse|PostToolUse|PostToolUseFailure|UserPromptSubmit|Notification|Stop|PermissionRequest|Interrupt> [--vendor <id>]")
		os.Exit(1)
	}
	event := args[0]
	if event == shellTabEndArg {
		os.Exit(runShellTabEnd(args[1:]))
	}
	vendor := hookVendor(args[1:])

	raw, err := io.ReadAll(os.Stdin)
	if err != nil {
		os.Exit(0)
	}
	adapter := hookAdapterFor(vendor)
	if inShellTab(tabID, os.Getenv(shellTabEnv)) {
		startShellTabEnd()
		adapter.emit(shellTabFallback(event))
		os.Exit(0)
	}
	payload, err := adapter.decode(raw)
	if err != nil {
		os.Exit(0)
	}

	payload.TabID = tabID
	payload.Vendor = vendor
	if payload.Vendor == "" {
		payload.Vendor = "claude"
	}
	payload.Raw = raw

	projectDir := payload.Cwd
	if payload.ProjectDir != "" {
		projectDir = payload.ProjectDir
	}
	proj, err := storeProject(payload, projectDir)
	if err != nil {
		var result hookResult
		if event == "PreToolUse" && payload.TabID != "" {
			if verdict := dangerDecision(payload); verdict != nil {
				result = dangerResult(payload, *verdict)
				adapter.emit(result)
			}
		}
		recordBehavior(event, payload, "", result)
		os.Exit(0)
	}

	store, err := session.Open(session.DBPath(), proj.ID)
	if err != nil {
		os.Exit(0)
	}
	defer store.Close()

	recordTabState(store, event, payload)

	var result hookResult
	switch event {
	case "SessionStart":
		result = hookSessionStart(store, payload, proj.Path)
	case "SessionEnd":
		hookSessionEnd(store, payload)
	case "PreToolUse":
		result = hookPreToolUse(store, payload, proj.Path)
	case "PostToolUse":
		result = hookPostToolUse(store, payload, proj.Path)
	case "PostToolUseFailure":
		logShellWrites(store, payload, proj.Path)
	case "UserPromptSubmit":
		result = hookUserPromptSubmit(store, payload)
	}
	recordCodexContext(store, event, payload)
	recordTurns(store, event, payload)
	recordBehavior(event, payload, proj.ID, result)
	adapter.emit(result)
}

func hookSessionStart(store *session.Store, payload hookEvent, projectPath string) hookResult {
	var startErr error
	if payload.PreserveSessionState {
		startErr = store.EnsureOpen(payload.SessionID)
	} else {
		startErr = store.Start(payload.SessionID)
	}
	if startErr != nil {
		fmt.Fprintf(os.Stderr, "lgrass: recording the session failed: %v\n", startErr)
	}
	if payload.TabID != "" && payload.SessionID != "" {
		store.RecordTabSession(payload.TabID, payload.SessionID)
	}
	if payload.TabID != "" {
		store.ClearMarks(payload.TabID)
	}
	store.DropShellCalls(payload.SessionID)
	// Laws a briefing printed are gone from context after a compaction or in a new conversation; a resume replays them.
	if payload.SessionID != "" && payload.SessionSource != "resume" {
		store.ClearLawsRead(payload.SessionID)
	}

	var parts []string
	if payload.Vendor == "agy" && payload.TabID != "" {
		parts = append(parts, agyOrientation(store, payload.TabID))
	}
	if lawsNeeded(payload) {
		if summary := projectLaws(projectPath); summary != "" {
			parts = append(parts, summary)
		}
	}
	if payload.SessionSource == "compact" {
		if note := workingProjectNote(store, payload.TabID); note != "" {
			parts = append(parts, note)
		}
	}
	if payload.TabID != "" {
		parts = append(parts, session.FormatPrefixNote())
		// Ahead of the how reminder: a tab working for the human in a sibling switches before `lgrass how` reads it.
		if line := groupStartLine(store, payload.TabID, projectPath); line != "" {
			parts = append(parts, line)
			settleFocusNotes(store, payload.TabID)
		}
		if hasBiblio(projectPath) {
			parts = append(parts, session.FormatHowReminder())
		}
	}
	if member, group, ok := liveThinker(store, payload.TabID); ok {
		parts = append(parts, session.FormatThinkerStart(member, group))
	} else if member, group, ok := liveCollaborator(store, payload.TabID); ok {
		parts = append(parts, session.FormatCollaboratorStart(member, group))
	}
	parts = append(parts, notificationContext(store, payload.TabID, false)...)
	return newHookResult("SessionStart", "", parts)
}

// SessionEnd never sets the tab's session: Codex sends none for the session a /clear leaves, and on /resume it names the session being resumed, sometimes a minute late for the one left.
func hookSessionEnd(store *session.Store, payload hookEvent) {
	store.End(payload.SessionID)
}

// Codex and Antigravity identify the active conversation on each prompt and tool call. Claude's SessionStart fires on every conversation switch, so its tabs skip the per-call write.
func recordPromptTabSession(store *session.Store, payload hookEvent) {
	if (payload.Vendor != "codex" && payload.Vendor != "agy") || payload.TabID == "" || payload.SessionID == "" {
		return
	}
	store.RecordTabSession(payload.TabID, payload.SessionID)
}

// A Claude tab spawned by lemongrass carries the laws in its system prompt, which a resumed session replays from its start.
func lawsNeeded(payload hookEvent) bool {
	return payload.Vendor == "agy" || os.Getenv(lawsInPromptEnv) == "" || payload.SessionSource == "resume"
}

// Missing biblio/laws/summary.md is not an error -- most projects have no laws to deliver.
func lawsSummary(projectPath string) string {
	data, err := os.ReadFile(filepath.Join(projectPath, "biblio", "laws", "summary.md"))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(data))
}

func hookPreToolUse(store *session.Store, payload hookEvent, projectPath string) hookResult {
	recordPromptTabSession(store, payload)
	filePaths := toolFilePaths(payload)

	// A gate a project sets applies to any call that reaches it, so a call is judged by every project in roots.
	roots := callRoots(payload, projectPath)
	if payload.ToolName == "EnterPlanMode" && anyBiblio(roots) {
		return newHookResult("PreToolUse", "deny", []string{session.FormatPlanModeDeny()}).refusedBy(gatePlanMode)
	}

	_, _, deny := thinkerGateDecision(store, payload)
	if deny != "" {
		return newHookResult("PreToolUse", "deny", []string{deny}).refusedBy(gateThinker)
	}
	if deny := collaboratorGateDeny(store, payload); deny != "" {
		return newHookResult("PreToolUse", "deny", []string{deny}).refusedBy(gateCollaborator)
	}
	if deny := wrapUpGateDeny(store, payload, roots); deny != "" {
		return newHookResult("PreToolUse", "deny", []string{deny}).refusedBy(gateWrapUp)
	}

	if payload.TabID != "" {
		if verdict := dangerDecision(payload); verdict != nil {
			return dangerResult(payload, *verdict)
		}
	}

	if payload.EnforceBibliothek {
		for _, root := range roots {
			if !hasBiblio(root) {
				continue
			}
			if deny := memoryFeedbackDeny(store, payload, root); deny != "" {
				return newHookResult("PreToolUse", "deny", []string{deny}).refusedBy(gateMemory)
			}
		}
	}

	if anyBiblio(roots) {
		if deny := closeGateDeny(store, payload); deny != "" {
			return newHookResult("PreToolUse", "deny", []string{deny}).refusedBy(gateClose)
		}
		if deny := tempWriteDeny(payload, roots...); deny != "" {
			return newHookResult("PreToolUse", "deny", []string{deny}).refusedBy(gateTempWrite)
		}
	}

	var parts []string

	if isFileEdit(payload) && payload.Vendor != "agy" {
		for _, filePath := range filePaths {
			if hits, err := store.RecentActivity(payload.SessionID, filePath, collisionWindow); err == nil && len(hits) > 0 {
				if w := session.FormatCollisionWarning(hits); w != "" {
					parts = append(parts, w)
				}
			}
		}
	}
	if os.Getenv(replayEnv) == "" && payload.Vendor != "agy" {
		parts = append(parts, notificationContext(store, payload.TabID, false)...)
	}
	recordShellStart(store, payload)

	return newHookResult("PreToolUse", "allow", parts)
}

// The thinker this tab is in its live group, if any. Any lookup failure reads as not a thinker, so a store problem never blocks a tool call.
func liveThinker(store *session.Store, tab string) (session.Member, session.Group, bool) {
	if tab == "" {
		return session.Member{}, session.Group{}, false
	}
	group, member, err := store.LiveMembership(tab)
	if err != nil || member.Role != session.RoleThinker {
		return session.Member{}, session.Group{}, false
	}
	return member, group, true
}

// Any tool call, allowed or denied, comes after the model answered the first request, so the app can start the thinkers it held back to read the same cached system prompt. A var so tests can see the call.
var announceThinkerStarted = func(tab string) {
	workgroup.ThinkerStarted(workgroup.AppSocketPath(), tab)
}

// Applies the thinker gates and records a skill load. Returns the tab's member row, whether it is a thinker, and a deny message or "".
func thinkerGateDecision(store *session.Store, payload hookEvent) (session.Member, bool, string) {
	member, _, ok := liveThinker(store, payload.TabID)
	if !ok {
		return session.Member{}, false, ""
	}
	marks, err := store.Marks(payload.TabID)
	if err != nil {
		return member, true, ""
	}
	if !marks[session.FirstToolMark] {
		store.MarkReady(payload.TabID, session.FirstToolMark)
		marks[session.FirstToolMark] = true
		announceThinkerStarted(payload.TabID)
	}
	commands := member.RequiredCommands()
	if ran := requiredCommandRun(payload.ToolName, payload.ToolInput, commands); ran != "" {
		store.MarkReady(payload.TabID, session.CommandMark(ran))
		marks[session.CommandMark(ran)] = true
	}
	deny, loaded := thinkerGate(thinkerGateInput{
		ToolName:  payload.ToolName,
		ToolInput: payload.ToolInput,
		Required:  member.RequiredSkills(),
		Commands:  commands,
		Marks:     marks,
	})
	if loaded != "" {
		store.MarkReady(payload.TabID, session.SkillMark(loaded))
	}
	return member, true, deny
}

func hookPostToolUse(store *session.Store, payload hookEvent, projectPath string) hookResult {
	store.Touch(payload.SessionID)
	if payload.TabID != "" {
		store.TouchTab(payload.TabID)
	}

	var written []string
	if isFileEdit(payload) {
		for _, filePath := range toolFilePaths(payload) {
			store.LogFileActivity(payload.SessionID, filePath)
		}
		written = absolutePaths(toolFilePaths(payload), payload.Cwd)
	}
	written = append(written, logShellWrites(store, payload, projectPath)...)

	var parts []string
	if payload.Vendor == "agy" {
		// Tool hook context is not documented by agy; the next PreInvocation delivers pending notes.
		return hookResult{}
	}
	parts = append(parts, notificationContext(store, payload.TabID, false)...)
	if launch, err := project.Resolve(projectPath); err == nil {
		parts = append(parts, writeTips(store, payload.TabID, launch, written)...)
	}

	if fire, err := store.IncrementNudgeCounter(payload.SessionID, nudgeThreshold); err == nil && fire {
		if liveness, err := store.Liveness(payload.SessionID, idleThreshold); err == nil {
			parts = append(parts, session.FormatNudge(liveness))
		}
		if hasBiblio(projectPath) {
			var userTips []string
			if tips, err := store.ListTips(); err == nil {
				for _, t := range tips {
					userTips = append(userTips, t.Message)
				}
			}
			parts = append(parts, session.RandomTipFrom(userTips))
		}
	}

	return newHookResult("PostToolUse", "", parts)
}

// The app holds typed nudges while the human writes a draft, so the human's own prompt carries whatever was held.
func hookUserPromptSubmit(store *session.Store, payload hookEvent) hookResult {
	wrapUpPrompt(store, payload)
	var parts []string
	if payload.Vendor == "agy" {
		compaction, renewed := agyCompactionContext(store, payload)
		parts = append(parts, compaction...)
		if !payload.Continuation {
			recordPromptTabSession(store, payload)
			resumed := agyResumeContext(store, payload)
			if !renewed {
				parts = append(parts, resumed...)
			}
		}
	} else {
		recordPromptTabSession(store, payload)
	}
	parts = append(parts, notificationContext(store, payload.TabID, !payload.Continuation)...)
	return newHookResult("UserPromptSubmit", "", parts)
}

func hasBiblio(projectPath string) bool {
	info, err := os.Stat(filepath.Join(projectPath, "biblio"))
	return err == nil && info.IsDir()
}

// Surfaces the tab's pending notifications once, other kinds included since the tab is already working, then marks them sent so the next tool call does not repeat them. A focus row waits for atPrompt, the human's next prompt.
func notificationContext(store *session.Store, tab string, atPrompt bool) []string {
	if tab == "" {
		return nil
	}
	surface := store.SurfaceableAtTool
	if atPrompt {
		surface = store.SurfaceableForTab
	}
	pending, err := surface(tab)
	if err != nil || pending.Empty() {
		return nil
	}
	store.MarkNotificationsSent(pending.RowIDs())
	// Branch moves that cancel out leave no text, and their rows are settled all the same.
	text := store.NotificationText(pending)
	if text == "" {
		return nil
	}
	return []string{text}
}

// hookVendor reads `--vendor <name>` after the event, which the keeper writes into Codex hook commands on every OS.
// The LGRASS_HOOK_VENDOR environment prefix is the older form, still read for Codex sessions whose hook config
// predates the change; it was POSIX shell syntax, which Windows hook runners do not read.
func hookVendor(args []string) string {
	for i := 0; i+1 < len(args); i++ {
		if args[i] == "--vendor" {
			return args[i+1]
		}
	}
	return os.Getenv("LGRASS_HOOK_VENDOR")
}

func hookAdapterFor(vendor string) hookAdapter {
	if vendor == "agy" {
		return agyHookAdapter{}
	}
	if vendor == "codex" {
		return codexHookAdapter{}
	}
	return claudeHookAdapter{}
}

type hookAdapter interface {
	decode([]byte) (hookEvent, error)
	emit(hookResult)
}

func isFileEdit(payload hookEvent) bool {
	return payload.ToolName == "Write" || payload.ToolName == "Edit" || payload.ToolName == "apply_patch"
}

func toolFilePaths(payload hookEvent) []string {
	var input fileToolInput
	if err := json.Unmarshal(payload.ToolInput, &input); err == nil && input.FilePath != "" {
		return []string{input.FilePath}
	}
	if payload.ToolName != "apply_patch" {
		return nil
	}
	var patch patchToolInput
	if err := json.Unmarshal(payload.ToolInput, &patch); err != nil {
		return nil
	}
	return patchFilePaths(patch.Command)
}

// patchFilePaths is every file a patch adds, deletes, updates or renames to, a rename's destination included.
func patchFilePaths(command string) []string {
	return patchPaths(command, "*** Add File: ", "*** Delete File: ", "*** Update File: ", "*** Move to: ")
}

func patchDeletedPaths(payload hookEvent) []string {
	if payload.ToolName != "apply_patch" {
		return nil
	}
	var patch patchToolInput
	if err := json.Unmarshal(payload.ToolInput, &patch); err != nil {
		return nil
	}
	return patchPaths(patch.Command, "*** Delete File: ")
}

func patchPaths(command string, prefixes ...string) []string {
	seen := map[string]bool{}
	var paths []string
	for _, line := range strings.Split(command, "\n") {
		for _, prefix := range prefixes {
			if !strings.HasPrefix(line, prefix) {
				continue
			}
			path := strings.TrimSpace(strings.TrimPrefix(line, prefix))
			if path != "" && !seen[path] {
				seen[path] = true
				paths = append(paths, path)
			}
			break
		}
	}
	return paths
}
