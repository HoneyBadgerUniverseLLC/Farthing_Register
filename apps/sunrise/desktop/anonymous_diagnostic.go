// SPDX-FileCopyrightText: 2020-2026 Honey Badger Universe LLC
// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"encoding/json"
	"errors"

	"github.com/James-HoneyBadger/hb-sunrise/pkg/converters/msmoney"
)

// AnonymousDiagnostic returns an opt-in, counts-only summary of the open
// extraction. It never writes to disk, reads the source again or transmits
// anything. The session hash is checked locally, never included in the output.
func (a *App) AnonymousDiagnostic(sessionHash string) (string, error) {
	a.sessionMu.Lock()
	defer a.sessionMu.Unlock()
	if a.session == nil || a.extracted == nil || sessionHash != a.session.File.Sha256 {
		return "", errors.New("open the source again before preparing the diagnostic")
	}
	return anonymousDiagnostic(a.extracted, a.session.Validation)
}

// Only fixed keys and integer counts can reach the JSON encoder. The
// source values and diagnostic messages must never be serialized.
func anonymousDiagnostic(data *msmoney.ExtractedData, findings []findingView) (string, error) {
	counts := map[string]int{
		"schema_version":                   1,
		"accounts":                         len(data.Accounts),
		"recovered_rows":                   len(data.Transactions),
		"row_aliases_suppressed":           data.Diagnostics.RowAliases,
		"corrupt_rows":                     data.Diagnostics.CorruptRows,
		"unresolved_rows":                  data.Diagnostics.UnresolvedRows,
		"corrupt_definitions":              data.Diagnostics.CorruptDefinitions,
		"unreadable_catalog_entries":       data.Diagnostics.UnknownCatalogEntries,
		"skipped_rows":                     data.Skipped.Total(),
		"skipped_split_totals":             data.Skipped.SplitTotals,
		"skipped_investments":              data.Skipped.Investments,
		"skipped_zero_amount":              data.Skipped.NoAmount,
		"skipped_no_handle":                data.Skipped.NoSourceHandle,
		"skipped_unreadable_amount":        data.Skipped.UnreadableAmount,
		"skipped_no_account_or_date":       data.Skipped.NoAccountOrDate,
		"skipped_receiving_postings":       data.Skipped.TransferReceivingSide,
		"skipped_unknown_transfer_account": data.Skipped.TransferWithoutAccount,
		"income_rows":                      0, "expense_rows": 0, "transfer_rows": 0,
		"transfer_amount_unknown": 0, "split_fragments": 0,
		"split_fragments_unknown_parent": 0, "known_split_groups": 0,
		"distinct_known_handles": 0, "rows_unknown_handle": 0,
		"repeated_handle_groups": 0, "extra_rows_sharing_handle": 0,
		"confirmed_findings": 0, "uncertain_findings": 0, "info_findings": 0,
		"possible_duplicate_groups": 0, "repeated_handle_findings": 0,
		"transfer_fallback_findings": 0, "orphan_transfer_findings": 0,
		"transfer_mismatch_findings": 0, "split_mismatch_findings": 0,
		"split_incomplete_findings": 0, "split_invalid_link_findings": 0,
		"split_broken_reference_findings": 0,
	}
	handles := make(map[int64]int)
	parents := make(map[int64]bool)
	for _, t := range data.Transactions {
		if t.SourceHandle == 0 {
			counts["rows_unknown_handle"]++
		} else {
			handles[t.SourceHandle]++
		}
		if t.Split {
			counts["split_fragments"]++
			if parent := t.SplitParentHandle(); parent != 0 {
				parents[parent] = true
			} else {
				counts["split_fragments_unknown_parent"]++
			}
		}
		switch t.Type {
		case msmoney.ExtractedTypeIncome:
			counts["income_rows"]++
		case msmoney.ExtractedTypeExpense:
			counts["expense_rows"]++
		case msmoney.ExtractedTypeTransfer:
			counts["transfer_rows"]++
			if t.TransferAmount == 0 {
				counts["transfer_amount_unknown"]++
			}
		}
	}
	counts["distinct_known_handles"] = len(handles)
	counts["known_split_groups"] = len(parents)
	for _, n := range handles {
		if n > 1 {
			counts["repeated_handle_groups"]++
			counts["extra_rows_sharing_handle"] += n - 1
		}
	}
	for _, f := range findings {
		switch msmoney.Severity(f.Severity) {
		case msmoney.SeverityConfirmed:
			counts["confirmed_findings"]++
		case msmoney.SeverityUncertain:
			counts["uncertain_findings"]++
		case msmoney.SeverityInfo:
			counts["info_findings"]++
		}
		switch msmoney.FindingKind(f.Kind) {
		case msmoney.FindingDuplicateTransaction:
			counts["possible_duplicate_groups"]++
		case msmoney.FindingRepeatedSourceHandle:
			counts["repeated_handle_findings"]++
		case msmoney.FindingTransferAmountFallback:
			counts["transfer_fallback_findings"]++
		case msmoney.FindingOrphanTransferAccount:
			counts["orphan_transfer_findings"]++
		case msmoney.FindingTransferAmountMismatch:
			counts["transfer_mismatch_findings"]++
		case msmoney.FindingSplitTotalMismatch:
			counts["split_mismatch_findings"]++
		case msmoney.FindingSplitIncomplete:
			counts["split_incomplete_findings"]++
		case msmoney.FindingSplitInvalidLinks:
			counts["split_invalid_link_findings"]++
		case msmoney.FindingSplitBrokenReference:
			counts["split_broken_reference_findings"]++
		}
	}
	encoded, err := json.MarshalIndent(counts, "", "  ")
	return string(encoded), err
}
