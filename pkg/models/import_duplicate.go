// SPDX-FileCopyrightText: 2020-2026 Honey Badger Universe LLC
// SPDX-License-Identifier: GPL-3.0-or-later

package models

// Sources and confidence levels of a possible duplicate found during import
// review. A match is review evidence, never a decision to drop a row.
const (
	ImportDuplicateSourceExisting = "existing"
	ImportDuplicateSourceBatch    = "batch"

	ImportDuplicateConfidenceExact    = "exact"
	ImportDuplicateConfidenceProbable = "probable"
)

// ImportDuplicateMatch describes one existing ledger transaction or one other
// row in the same file that looks like the imported row. Reasons explain the
// evidence in user-facing terms.
type ImportDuplicateMatch struct {
	Source               string          `json:"source"`
	Confidence           string          `json:"confidence"`
	Reasons              []string        `json:"reasons"`
	TransactionId        int64           `json:"transactionId,string,omitempty"`
	Time                 int64           `json:"time,omitempty"`
	UtcOffset            int16           `json:"utcOffset,omitempty"`
	Type                 TransactionType `json:"type,omitempty"`
	AccountId            int64           `json:"accountId,string,omitempty"`
	DestinationAccountId int64           `json:"destinationAccountId,string,omitempty"`
	SourceAmount         int64           `json:"sourceAmount,omitempty"`
	DestinationAmount    int64           `json:"destinationAmount,omitempty"`
	Comment              string          `json:"comment,omitempty"`
	BatchIndex           int32           `json:"batchIndex,omitempty"`
}

// ImportDuplicateReview is the duplicate review attached to one parsed import
// row. Truncated means more candidate matches existed than were listed.
type ImportDuplicateReview struct {
	Matches   []*ImportDuplicateMatch `json:"matches"`
	Truncated bool                    `json:"truncated"`
}

// ImportDuplicateSummary summarizes the duplicate review of the whole file.
type ImportDuplicateSummary struct {
	Checked               int32  `json:"checked"`
	RowsWithMatches       int32  `json:"rowsWithMatches"`
	RowsWithExistingMatch int32  `json:"rowsWithExistingMatch"`
	RowsWithBatchMatch    int32  `json:"rowsWithBatchMatch"`
	ExactMatchCount       int32  `json:"exactMatchCount"`
	ProbableMatchCount    int32  `json:"probableMatchCount"`
	Truncated             bool   `json:"truncated"`
	ExistingScanTruncated bool   `json:"existingScanTruncated"`
	Unavailable           bool   `json:"unavailable,omitempty"`
	Notice                string `json:"notice,omitempty"`
}

// ImportSkippedBreakdown reports, by reason, how many source records were
// skipped while decoding an import file. It carries counts only, never financial
// values.
type ImportSkippedBreakdown struct {
	SplitTotals            int32 `json:"splitTotals"`
	Investments            int32 `json:"investments"`
	NoAmount               int32 `json:"noAmount"`
	NoSourceHandle         int32 `json:"noSourceHandle"`
	UnreadableAmount       int32 `json:"unreadableAmount"`
	NoAccountOrDate        int32 `json:"noAccountOrDate"`
	TransferReceivingSide  int32 `json:"transferReceivingSide"`
	TransferWithoutAccount int32 `json:"transferWithoutAccount"`
}

// ImportPreviewDiagnostics carries safe decoder counts for the import preview.
type ImportPreviewDiagnostics struct {
	SourceFormat           string                  `json:"sourceFormat,omitempty"`
	ParsedCount            int32                   `json:"parsedCount"`
	SkippedCount           int32                   `json:"skippedCount"`
	SkippedReasons         []string                `json:"skippedReasons,omitempty"`
	SkippedBreakdown       *ImportSkippedBreakdown `json:"skippedBreakdown,omitempty"`
	DecodingProblemCount   int32                   `json:"decodingProblemCount,omitempty"`
	DecodingProblemSummary string                  `json:"decodingProblemSummary,omitempty"`
}
