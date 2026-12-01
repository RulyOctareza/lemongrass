// SPDX-License-Identifier: MPL-2.0
// Copyright (C) 2026 The Lemongrass Authors

package vault

import (
	"testing"
	"time"
)

func TestAskOutcomesReportedOncePerEnd(t *testing.T) {
	s, clock, _ := newTestAskStore()
	type outcome struct {
		id, state string
		decided   time.Time
	}
	var got []outcome
	s.OnOutcome = func(a Ask, decided time.Time) { got = append(got, outcome{a.ID, a.State, decided}) }
	filed := clock.now()

	declined, _ := s.Create(AskInput{Type: AskCommand, TabID: "t", Cwd: askCwd, Command: "git push --force", Rule: "git-push-force"})
	executed, _ := s.Create(commandAsk("t", "make deploy"))
	aborted, _ := s.Create(commandAsk("t", "make other"))
	expiring, _ := s.Create(commandAsk("t2", "make later"))

	clock.advance(time.Minute)
	if err := s.Decline(declined.ID, "no", nil); err != nil {
		t.Fatal(err)
	}
	clock.advance(time.Minute)
	if _, err := s.Start(executed.ID); err != nil {
		t.Fatal(err)
	}
	started := clock.now()
	clock.advance(time.Minute)
	s.Finish(executed.ID, AskResult{})
	if _, err := s.Start(aborted.ID); err != nil {
		t.Fatal(err)
	}
	s.Abort(aborted.ID)
	clock.advance(AskLifetime)
	s.Sweep()

	byID := map[string]outcome{}
	for _, o := range got {
		if _, dup := byID[o.id]; dup {
			t.Errorf("ask %s reported twice", o.id)
		}
		byID[o.id] = o
	}
	if o := byID[declined.ID]; o.state != AskDeclined || !o.decided.Equal(filed.Add(time.Minute)) {
		t.Errorf("declined = %+v", o)
	}
	if o := byID[executed.ID]; o.state != AskAnswered || !o.decided.Equal(started) {
		t.Errorf("executed = %+v, want decided at the start %v", o, started)
	}
	if o := byID[expiring.ID]; o.state != AskExpired {
		t.Errorf("expiring = %+v", o)
	}
	if o := byID[aborted.ID]; o.state != AskExpired {
		t.Errorf("an aborted command should wait and then expire, got %+v", o)
	}
	if len(got) != 4 {
		t.Errorf("outcomes = %+v", got)
	}
}
