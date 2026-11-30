// SPDX-License-Identifier: MPL-2.0
// Copyright (C) 2026 The Lemongrass Authors

package agentusage

import (
	"bytes"
	"math"
	"os"
	"testing"
	"time"
)

func TestAgyStatuslineFixture(t *testing.T) {
	payload, err := os.ReadFile("testdata/agy-statusline.json")
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(payload, []byte("email")) {
		t.Fatal("fixture contains account identity")
	}
	home := t.TempDir()
	now := time.Date(2026, 11, 8, 5, 0, 0, 0, time.UTC)
	if err := RecordAgy(home, payload, now); err != nil {
		t.Fatal(err)
	}
	if err := RecordAgyContext(home, "agy-tab", payload, now); err != nil {
		t.Fatal(err)
	}
	rec, ok, err := ReadAgy(home)
	if err != nil || !ok {
		t.Fatalf("read: ok=%v err=%v", ok, err)
	}
	if rec.Gemini == nil || math.Abs(rec.Gemini.UsedPercent-8.36264) > 0.00001 || rec.ThirdParty == nil || rec.ThirdParty.UsedPercent != 0 {
		t.Fatalf("quota: %+v", rec)
	}
	if rec.Gemini.ResetsAt != time.Date(2026, 11, 15, 4, 17, 18, 0, time.UTC).Unix() {
		t.Fatal("incorrect reset")
	}
	contexts, err := ReadContexts(home)
	if err != nil || contexts["agy-tab"].UsedTokens != 7206 || contexts["agy-tab"].WindowTokens != 1048576 || contexts["agy-tab"].Vendor != "agy" {
		t.Fatalf("contexts: %v %v", contexts, err)
	}
	before, _ := os.ReadFile(agyPath(home))
	if err := RecordAgy(home, payload, now.Add(2*time.Minute)); err != nil {
		t.Fatal(err)
	}
	after, _ := os.ReadFile(agyPath(home))
	if !bytes.Equal(before, after) {
		t.Fatal("unchanged quota rewritten")
	}
	report := Collect(home, t.TempDir(), nil, now)
	if report.Agy == nil || len(report.Agy.Windows) != 2 || report.Agy.Windows[0].Label != "7d" || report.Agy.Windows[1].Label != "3p 7d" {
		t.Fatalf("report: %+v", report.Agy)
	}
	report = Collect(home, t.TempDir(), nil, now.Add(8*24*time.Hour))
	if !report.Agy.Windows[0].Reset || report.Agy.Windows[0].UsedPercent != 0 {
		t.Fatal("reset not applied")
	}
}

func TestAgyFourBucketsAndZeroEpochReset(t *testing.T) {
	home := t.TempDir()
	now := time.Date(2026, 11, 30, 9, 35, 0, 0, time.UTC)
	payload := []byte(`{
		"plan_tier": "Google AI Pro",
		"quota": {
			"gemini-5h": {"remaining_fraction": 0.6768416, "reset_time": "2026-11-30T13:37:45Z", "reset_in_seconds": 14523},
			"gemini-weekly": {"remaining_fraction": 0.25655845, "reset_time": "2026-12-04T10:53:53Z", "reset_in_seconds": 350291},
			"3p-5h": {"remaining_fraction": 1, "reset_time": "1970-01-01T00:00:00Z", "reset_in_seconds": 0},
			"3p-weekly": {"remaining_fraction": 1, "reset_time": "1970-01-01T00:00:00Z", "reset_in_seconds": 0}
		}
	}`)
	if err := RecordAgy(home, payload, now); err != nil {
		t.Fatal(err)
	}
	rec, ok, err := ReadAgy(home)
	if err != nil || !ok {
		t.Fatalf("read: ok=%v err=%v", ok, err)
	}
	if rec.GeminiFiveHour == nil || rec.GeminiFiveHour.WindowMinutes != 300 || math.Abs(rec.GeminiFiveHour.UsedPercent-32.31584) > 0.0001 {
		t.Fatalf("gemini 5h: %+v", rec.GeminiFiveHour)
	}
	if rec.Gemini == nil || rec.Gemini.WindowMinutes != 10080 || math.Abs(rec.Gemini.UsedPercent-74.344155) > 0.0001 {
		t.Fatalf("gemini 7d: %+v", rec.Gemini)
	}
	if rec.ThirdPartyFiveHour == nil || rec.ThirdPartyFiveHour.ResetsAt != 0 || rec.ThirdPartyFiveHour.WindowMinutes != 300 {
		t.Fatalf("3p 5h: %+v", rec.ThirdPartyFiveHour)
	}
	if rec.ThirdParty == nil || rec.ThirdParty.ResetsAt != 0 || rec.ThirdParty.WindowMinutes != 10080 {
		t.Fatalf("3p 7d: %+v", rec.ThirdParty)
	}

	// Unchanged four-bucket payload does not rewrite the record.
	before, _ := os.ReadFile(agyPath(home))
	if err := RecordAgy(home, payload, now.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	after, _ := os.ReadFile(agyPath(home))
	if !bytes.Equal(before, after) {
		t.Fatal("unchanged four-bucket quota rewritten")
	}

	report := Collect(home, t.TempDir(), nil, now)
	if report.Agy == nil || len(report.Agy.Windows) != 4 {
		t.Fatalf("report: %+v", report.Agy)
	}
	wantLabels := []string{"5h", "7d", "3p 5h", "3p 7d"}
	for i, want := range wantLabels {
		if report.Agy.Windows[i].Label != want {
			t.Fatalf("window[%d] label = %q, want %q", i, report.Agy.Windows[i].Label, want)
		}
	}
	if report.Agy.Windows[2].Reset || report.Agy.Windows[2].ResetsAt != 0 {
		t.Fatalf("3p 5h should remain inactive without reset flag: %+v", report.Agy.Windows[2])
	}

	// Partial update omitting gemini-5h keeps it until its reset.
	if err := RecordAgy(home, []byte(`{"quota":{"gemini-weekly":{"remaining_fraction":0.2,"reset_time":"2026-12-04T10:53:53Z"}}}`), now.Add(2*time.Minute)); err != nil {
		t.Fatal(err)
	}
	rec, _, _ = ReadAgy(home)
	if rec.GeminiFiveHour == nil || math.Abs(rec.Gemini.UsedPercent-80) > 0.0001 {
		t.Fatalf("after partial update: %+v", rec)
	}
}

func TestAgyLegacyRecordCompatibility(t *testing.T) {
	home := t.TempDir()
	now := time.Date(2026, 11, 30, 10, 0, 0, 0, time.UTC)
	if err := os.MkdirAll(Dir(home), 0o700); err != nil {
		t.Fatal(err)
	}
	legacy := []byte(`{"gemini":{"used_percent":12.5,"resets_at":1893456000,"window_minutes":10080},"third_party":{"used_percent":0,"resets_at":1893456000,"window_minutes":10080},"seen_at":1796030000}` + "\n")
	if err := os.WriteFile(agyPath(home), legacy, 0o600); err != nil {
		t.Fatal(err)
	}
	report := Collect(home, t.TempDir(), nil, now)
	if report.Agy == nil || len(report.Agy.Windows) != 2 || report.Agy.Windows[0].Label != "7d" || report.Agy.Windows[1].Label != "3p 7d" {
		t.Fatalf("legacy report: %+v", report.Agy)
	}
}

func TestAgyPartialAndChangedQuota(t *testing.T) {
	home := t.TempDir()
	now := time.Unix(1000, 0)
	first := []byte(`{"quota":{"gemini-weekly":{"remaining_fraction":0.8,"reset_time":"2030-01-01T00:00:00Z"},"3p-weekly":{"remaining_fraction":1,"reset_time":"2030-01-01T00:00:00Z"}}}`)
	if err := RecordAgy(home, first, now); err != nil {
		t.Fatal(err)
	}
	if err := RecordAgy(home, []byte(`{"quota":{"gemini-weekly":{"remaining_fraction":0.5,"reset_time":"2030-01-01T00:00:00Z"}}}`), now.Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	rec, _, _ := ReadAgy(home)
	if rec.Gemini.UsedPercent != 50 || rec.ThirdParty == nil || rec.SeenAt != 1001 {
		t.Fatalf("record: %+v", rec)
	}
}

func TestAgyEmptyAndMalformedPayload(t *testing.T) {
	home := t.TempDir()
	for _, p := range []string{`{}`, `{"quota":{}}`, `{"quota":{"gemini-weekly":{}}}`} {
		if err := RecordAgy(home, []byte(p), time.Now()); err != nil {
			t.Fatal(err)
		}
	}
	if _, ok, err := ReadAgy(home); err != nil || ok {
		t.Fatalf("empty record: %v %v", ok, err)
	}
	if err := RecordAgy(home, []byte(`{`), time.Now()); err == nil {
		t.Fatal("malformed payload accepted")
	}
}
