// SPDX-FileCopyrightText: 2020-2026 Honey Badger Universe LLC
// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"context"
	"encoding/json"
	"github.com/James-HoneyBadger/hb-sunrise/pkg/converters/msmoney/synthetic"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/James-HoneyBadger/hb-sunrise/pkg/converters/msmoney"
)

func TestAnonymousDiagnosticCountsOnly(t *testing.T) {
	const secret = "PRIVATE-SENTINEL-never-export"
	data := &msmoney.ExtractedData{
		Accounts:    []msmoney.ExtractedAccount{{Name: secret, Currency: secret}},
		Diagnostics: msmoney.ExtractedDiagnostics{RowAliases: 7, Samples: []string{secret}},
		Skipped:     msmoney.SkippedBreakdown{NoSourceHandle: 2},
		Transactions: []msmoney.ExtractedTransaction{
			{Account: secret, Memo: secret, Payee: secret, Category: secret, Currency: secret, SourceHandle: 987654321, SourceAmount: -123456789, Amount: 1234567, Time: time.Date(1987, 12, 3, 0, 0, 0, 0, time.UTC), Type: msmoney.ExtractedTypeExpense},
			{Account: secret, SourceHandle: 987654321, Type: msmoney.ExtractedTypeTransfer},
		},
	}
	findings := []findingView{
		{Severity: "confirmed", Kind: "repeated_source_handle", Account: secret, Message: secret, Amount: 1234567},
		{Severity: "uncertain", Kind: secret, Message: secret},
	}
	result, err := anonymousDiagnostic(data, findings)
	if err != nil {
		t.Fatal(err)
	}
	for _, forbidden := range []string{secret, "987654321", "123456789", "1234567", "1987-12-03"} {
		if strings.Contains(result, forbidden) {
			t.Fatalf("private value leaked: %q", forbidden)
		}
	}
	var counts map[string]int
	if err := json.Unmarshal([]byte(result), &counts); err != nil {
		t.Fatal(err)
	}
	for key, want := range map[string]int{"row_aliases_suppressed": 7, "recovered_rows": 2, "distinct_known_handles": 1, "repeated_handle_groups": 1, "extra_rows_sharing_handle": 1, "skipped_no_handle": 2, "confirmed_findings": 1, "uncertain_findings": 1, "repeated_handle_findings": 1, "transfer_amount_unknown": 1} {
		if counts[key] != want {
			t.Errorf("%s: %d, want %d", key, counts[key], want)
		}
	}
	if _, err := NewApp().AnonymousDiagnostic(secret); err == nil {
		t.Fatal("accepted nonexistent session")
	}
}

func TestAnonymousDiagnosticRejectsStaleSourceSession(t *testing.T) {
	a := NewApp()
	a.extracted = &msmoney.ExtractedData{}
	a.session = &extractionView{File: fileInfoView{Sha256: "fresh"}}
	if _, err := a.AnonymousDiagnostic("stale"); err == nil {
		t.Fatal("accepted stale source")
	}
	if _, err := a.AnonymousDiagnostic("fresh"); err != nil {
		t.Fatal(err)
	}
}

func TestFailedOpenInvalidatesPreviousSession(t *testing.T) {
	a := NewApp()
	a.session = &extractionView{File: fileInfoView{Sha256: "old"}}
	a.extracted = &msmoney.ExtractedData{}
	a.inspection = &inspectionSession{}
	if _, err := a.OpenPath(filepath.Join(t.TempDir(), "missing.mny")); err == nil {
		t.Fatal("missing file accepted")
	}
	if a.session != nil || a.extracted != nil || a.inspection != nil {
		t.Fatal("stale source retained")
	}
	if _, err := a.AnonymousDiagnostic("old"); err == nil {
		t.Fatal("stale diagnostic accepted")
	}
}
func TestInspectionRejectsChangedSource(t *testing.T) {
	a := NewApp()
	a.ctx = context.Background()
	path := filepath.Join(t.TempDir(), "synthetic.mny")
	if err := os.WriteFile(path, synthetic.MoneyFile(), 0600); err != nil {
		t.Fatal(err)
	}
	a.session = &extractionView{File: fileInfoView{Sha256: "different-source-hash"}}
	a.inspection = &inspectionSession{}
	if _, err := a.Inspect(path); err == nil {
		t.Fatal("changed source accepted")
	}
	if a.inspection != nil {
		t.Fatal("stale raw inspection retained")
	}
	if _, err := a.InspectRows("TRN", 0, 100); err == nil {
		t.Fatal("stale rows available")
	}
}
