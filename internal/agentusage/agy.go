// SPDX-License-Identifier: MPL-2.0
// Copyright (C) 2026 The Lemongrass Authors

package agentusage

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"github.com/faizalv/lemongrass/internal/agentconf"
)

type AgyRecord struct {
	GeminiFiveHour     *Window `json:"gemini_5h,omitempty"`
	Gemini             *Window `json:"gemini,omitempty"`
	ThirdPartyFiveHour *Window `json:"third_party_5h,omitempty"`
	ThirdParty         *Window `json:"third_party,omitempty"`
	SeenAt             int64   `json:"seen_at"`
}

type agyBucket struct {
	Remaining *float64  `json:"remaining_fraction"`
	ResetTime time.Time `json:"reset_time"`
}

func (b *agyBucket) window(minutes int) *Window {
	if b == nil || b.Remaining == nil {
		return nil
	}
	// Unused Antigravity buckets send Unix epoch zero (1970-01-01T00:00:00Z); clamp missing or zero-epoch
	// timestamps to 0 so callers treat them as inactive instead of a past reset time.
	var resetsAt int64
	if !b.ResetTime.IsZero() && b.ResetTime.Unix() > 0 {
		resetsAt = b.ResetTime.Unix()
	}
	return &Window{UsedPercent: (1 - *b.Remaining) * 100, ResetsAt: resetsAt, WindowMinutes: minutes}
}

func agyPath(home string) string { return filepath.Join(Dir(home), "agy.json") }

// RecordAgy saves only the quota figures. Other payload fields, including account identity, are never persisted.
func RecordAgy(home string, payload []byte, now time.Time) error {
	var p struct {
		Quota struct {
			GeminiFiveHour     *agyBucket `json:"gemini-5h"`
			Gemini             *agyBucket `json:"gemini-weekly"`
			ThirdPartyFiveHour *agyBucket `json:"3p-5h"`
			ThirdParty         *agyBucket `json:"3p-weekly"`
		} `json:"quota"`
	}
	if err := json.Unmarshal(payload, &p); err != nil {
		return fmt.Errorf("agentusage: parsing Antigravity statusline payload: %w", err)
	}
	rec := AgyRecord{
		GeminiFiveHour:     p.Quota.GeminiFiveHour.window(300),
		Gemini:             p.Quota.Gemini.window(10080),
		ThirdPartyFiveHour: p.Quota.ThirdPartyFiveHour.window(300),
		ThirdParty:         p.Quota.ThirdParty.window(10080),
		SeenAt:             now.Unix(),
	}
	if rec.GeminiFiveHour == nil && rec.Gemini == nil && rec.ThirdPartyFiveHour == nil && rec.ThirdParty == nil {
		return nil
	}
	if old, ok, err := ReadAgy(home); err == nil && ok {
		rec.GeminiFiveHour = keepUntilReset(rec.GeminiFiveHour, old.GeminiFiveHour, now)
		rec.Gemini = keepUntilReset(rec.Gemini, old.Gemini, now)
		rec.ThirdPartyFiveHour = keepUntilReset(rec.ThirdPartyFiveHour, old.ThirdPartyFiveHour, now)
		rec.ThirdParty = keepUntilReset(rec.ThirdParty, old.ThirdParty, now)
		if sameWindow(rec.GeminiFiveHour, old.GeminiFiveHour) &&
			sameWindow(rec.Gemini, old.Gemini) &&
			sameWindow(rec.ThirdPartyFiveHour, old.ThirdPartyFiveHour) &&
			sameWindow(rec.ThirdParty, old.ThirdParty) {
			return nil
		}
	}
	data, err := json.Marshal(rec)
	if err != nil {
		return err
	}
	return agentconf.WriteAtomic(agyPath(home), append(data, '\n'), 0o600)
}

func ReadAgy(home string) (AgyRecord, bool, error) {
	var rec AgyRecord
	data, err := os.ReadFile(agyPath(home))
	if errors.Is(err, fs.ErrNotExist) {
		return rec, false, nil
	}
	if err != nil {
		return rec, false, err
	}
	if err := json.Unmarshal(data, &rec); err != nil {
		return rec, false, fmt.Errorf("agentusage: parsing Antigravity quota record: %w", err)
	}
	return rec, true, nil
}
