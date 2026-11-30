// SPDX-License-Identifier: MPL-2.0
// Copyright (C) 2026 The Lemongrass Authors

package agentusage

import (
	"fmt"
	"time"
)

type ReportWindow struct {
	Label       string  `json:"label"`
	UsedPercent float64 `json:"used_percent"`
	ResetsAt    int64   `json:"resets_at"`
	// Reset is true once resets_at has passed: the agent has not reported since, but the window is known to be empty.
	Reset bool `json:"reset"`
}

type AccountUsage struct {
	Account string         `json:"account"`
	Windows []ReportWindow `json:"windows"`
	SeenAt  int64          `json:"seen_at"`
}

type CodexUsage struct {
	Windows  []ReportWindow `json:"windows"`
	PlanType string         `json:"plan_type,omitempty"`
	SeenAt   int64          `json:"seen_at"`
}

type AgyUsage struct {
	Windows []ReportWindow `json:"windows"`
	SeenAt  int64          `json:"seen_at"`
}

type Report struct {
	Claude []AccountUsage `json:"claude"`
	Codex  *CodexUsage    `json:"codex"`
	Agy    *AgyUsage      `json:"agy"`
	Errors []string       `json:"errors,omitempty"`
}

func Label(minutes int) string {
	switch {
	case minutes <= 0:
		return "?"
	case minutes%1440 == 0:
		return fmt.Sprintf("%dd", minutes/1440)
	case minutes%60 == 0:
		return fmt.Sprintf("%dh", minutes/60)
	default:
		return fmt.Sprintf("%dm", minutes)
	}
}

func reportWindow(w Window, now time.Time) ReportWindow {
	r := ReportWindow{Label: Label(w.WindowMinutes), UsedPercent: w.UsedPercent, ResetsAt: w.ResetsAt}
	if w.ResetsAt > 0 && w.ResetsAt <= now.Unix() {
		r.UsedPercent = 0
		r.Reset = true
	}
	return r
}

// Collect reads the last statusline records and the newest Codex snapshot. Sources without data are left out;
// a read failure is reported beside the rest instead of failing them.
func Collect(home, codexHome string, accounts []string, now time.Time) Report {
	report := Report{Claude: []AccountUsage{}}
	for _, account := range accounts {
		rec, ok, err := ReadClaude(home, account)
		if err != nil {
			report.Errors = append(report.Errors, err.Error())
			continue
		}
		if !ok {
			continue
		}
		usage := AccountUsage{Account: account, Windows: []ReportWindow{}, SeenAt: rec.SeenAt}
		for _, w := range []*Window{rec.FiveHour, rec.SevenDay} {
			if w != nil {
				usage.Windows = append(usage.Windows, reportWindow(*w, now))
			}
		}
		report.Claude = append(report.Claude, usage)
	}
	rec, ok, err := ReadCodex(codexHome)
	if err != nil {
		report.Errors = append(report.Errors, err.Error())
	} else if ok {
		usage := &CodexUsage{Windows: []ReportWindow{}, PlanType: rec.PlanType, SeenAt: rec.SeenAt}
		for _, w := range rec.Windows {
			usage.Windows = append(usage.Windows, reportWindow(w, now))
		}
		report.Codex = usage
	}
	agy, ok, err := ReadAgy(home)
	if err != nil {
		report.Errors = append(report.Errors, err.Error())
	} else if ok {
		usage := &AgyUsage{Windows: []ReportWindow{}, SeenAt: agy.SeenAt}
		for _, bucket := range []struct {
			label  string
			window *Window
		}{
			{"5h", agy.GeminiFiveHour},
			{"7d", agy.Gemini},
			{"3p 5h", agy.ThirdPartyFiveHour},
			{"3p 7d", agy.ThirdParty},
		} {
			if bucket.window != nil {
				w := reportWindow(*bucket.window, now)
				w.Label = bucket.label
				usage.Windows = append(usage.Windows, w)
			}
		}
		report.Agy = usage
	}
	return report
}
