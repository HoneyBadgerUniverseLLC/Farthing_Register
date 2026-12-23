// SPDX-FileCopyrightText: 2020-2026 Honey Badger Universe LLC
// SPDX-License-Identifier: GPL-3.0-or-later

package services

import (
	"sort"
	"strings"
	"unicode"

	"github.com/James-HoneyBadger/honey-ledger/pkg/core"
	"github.com/James-HoneyBadger/honey-ledger/pkg/errs"
	"github.com/James-HoneyBadger/honey-ledger/pkg/models"
)

// Bounds for the import duplicate review. They keep the review linear in the
// size of the import and honest about truncated results instead of comparing
// every row with every other row.
const (
	ImportDuplicateDefaultMaxMatchesPerRow = 5
	ImportDuplicateMaxComparisonsPerRow    = 16
	ImportDuplicateCandidateLimit          = 50000
	ImportDuplicateAccountBatchSize        = 200
)

// ImportDuplicateOptions bounds the duplicate review work.
type ImportDuplicateOptions struct {
	MaxMatchesPerRow      int
	MaxComparisonsPerRow  int
	ExistingScanTruncated bool
}

// DefaultImportDuplicateOptions returns the standard review bounds.
func DefaultImportDuplicateOptions() ImportDuplicateOptions {
	return ImportDuplicateOptions{
		MaxMatchesPerRow:     ImportDuplicateDefaultMaxMatchesPerRow,
		MaxComparisonsPerRow: ImportDuplicateMaxComparisonsPerRow,
	}
}

type importDuplicateKey struct {
	accountId int64
	dbType    models.TransactionDbType
	amount    int64
}

type importDuplicateComparable struct {
	dbType           models.TransactionDbType
	amount           int64
	currency         string
	localDay         int64
	text             string
	relatedAccountId int64
	relatedAmount    int64
	categoryId       int64
	hasCategory      bool
}

type importDuplicateImportRow struct {
	index       int
	key         importDuplicateKey
	row         importDuplicateComparable
	transaction *models.ImportTransaction
}

type importDuplicateExistingRow struct {
	transaction *models.Transaction
	key         importDuplicateKey
	row         importDuplicateComparable
}

// ImportDuplicateAccountIds returns the distinct accounts referenced by the
// parsed rows, in ascending order.
func ImportDuplicateAccountIds(imported models.ImportedTransactionSlice) []int64 {
	seen := make(map[int64]bool, len(imported))

	for _, transaction := range imported {
		if transaction == nil || transaction.Transaction == nil || transaction.AccountId <= 0 {
			continue
		}

		seen[transaction.AccountId] = true
	}

	ids := make([]int64, 0, len(seen))

	for id := range seen {
		ids = append(ids, id)
	}

	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })

	return ids
}

// ImportDuplicateQueryRange returns the unix-second bounds of existing ledger
// rows that can match the parsed rows: one local day either side of each
// transaction. It returns false when there is nothing to look up.
func ImportDuplicateQueryRange(imported models.ImportedTransactionSlice) (minUnixTime int64, maxUnixTime int64, ok bool) {
	padding := 2 * secondsPerDay

	for _, transaction := range imported {
		if transaction == nil || transaction.Transaction == nil {
			continue
		}

		unixTime := transaction.TransactionTime / 1000

		if !ok || unixTime-padding < minUnixTime {
			minUnixTime = unixTime - padding
		}

		if !ok || unixTime+padding > maxUnixTime {
			maxUnixTime = unixTime + padding
		}

		ok = true
	}

	return minUnixTime, maxUnixTime, ok
}

// GetImportDuplicateCandidates loads existing ledger transactions that can
// look like the parsed rows. The query is bounded by account batch, time range
// and an explicit row limit using the existing account/time index; the returned
// flag reports when the limit cut the scan short.
func (s *TransactionService) GetImportDuplicateCandidates(c core.Context, uid int64, accountIds []int64, minUnixTime int64, maxUnixTime int64, limit int) ([]*models.Transaction, bool, error) {
	if uid <= 0 {
		return nil, false, errs.ErrUserIdInvalid
	}

	if len(accountIds) < 1 {
		return nil, false, nil
	}

	if limit <= 0 {
		limit = ImportDuplicateCandidateLimit
	}

	uniqueIds := make([]int64, 0, len(accountIds))
	seen := make(map[int64]bool, len(accountIds))

	for _, accountId := range accountIds {
		if accountId <= 0 || seen[accountId] {
			continue
		}

		seen[accountId] = true
		uniqueIds = append(uniqueIds, accountId)
	}

	sort.Slice(uniqueIds, func(i, j int) bool { return uniqueIds[i] < uniqueIds[j] })

	minTransactionTime := minUnixTime * 1000
	maxTransactionTime := maxUnixTime*1000 + 999
	remaining := limit
	truncated := false
	candidates := make([]*models.Transaction, 0)

	for start := 0; start < len(uniqueIds) && remaining > 0; start += ImportDuplicateAccountBatchSize {
		end := min(start+ImportDuplicateAccountBatchSize, len(uniqueIds))
		batch := uniqueIds[start:end]

		rows := make([]*models.Transaction, 0)

		err := s.UserDataDB(uid).NewSession(c).
			Cols("transaction_id", "uid", "type", "category_id", "account_id", "related_account_id", "transaction_time", "timezone_utc_offset", "amount", "related_account_amount", "comment").
			Where("uid=? AND deleted=? AND transaction_time>=? AND transaction_time<=? AND type<>?", uid, false, minTransactionTime, maxTransactionTime, models.TRANSACTION_DB_TYPE_TRANSFER_IN).
			In("account_id", batch).
			OrderBy("transaction_time asc").
			Limit(remaining + 1).
			Find(&rows)

		if err != nil {
			return nil, false, err
		}

		if len(rows) > remaining {
			rows = rows[:remaining]
			truncated = true
			remaining = 0
		} else {
			remaining -= len(rows)
		}

		candidates = append(candidates, rows...)
	}

	return candidates, truncated, nil
}

type importDuplicateDecision struct {
	match   bool
	exact   bool
	reasons []string
}

// ReviewImportDuplicates compares parsed import rows with existing ledger rows
// and with other rows of the same file. It never changes either list: every
// match is evidence for the user to keep or skip a row explicitly.
func ReviewImportDuplicates(imported models.ImportedTransactionSlice, existing []*models.Transaction, accountCurrencies map[int64]string, options ImportDuplicateOptions) ([]*models.ImportDuplicateReview, *models.ImportDuplicateSummary) {
	if options.MaxMatchesPerRow <= 0 {
		options.MaxMatchesPerRow = ImportDuplicateDefaultMaxMatchesPerRow
	}

	if options.MaxComparisonsPerRow <= 0 {
		options.MaxComparisonsPerRow = ImportDuplicateMaxComparisonsPerRow
	}

	reviews := make([]*models.ImportDuplicateReview, len(imported))
	summary := &models.ImportDuplicateSummary{
		Checked:               int32(len(imported)),
		ExistingScanTruncated: options.ExistingScanTruncated,
	}

	importRows := make([]*importDuplicateImportRow, 0, len(imported))
	importBuckets := make(map[importDuplicateKey][]*importDuplicateImportRow)

	for index, transaction := range imported {
		reviews[index] = &models.ImportDuplicateReview{Matches: make([]*models.ImportDuplicateMatch, 0)}

		if transaction == nil || transaction.Transaction == nil || transaction.Amount == 0 {
			continue
		}

		currency := transaction.OriginalSourceAccountCurrency

		if currency == "" {
			currency = accountCurrencies[transaction.AccountId]
		}

		key := importDuplicateKey{accountId: transaction.AccountId, dbType: transaction.Type, amount: transaction.Amount}
		row := &importDuplicateImportRow{
			index:       index,
			key:         key,
			transaction: transaction,
			row: importDuplicateComparable{
				dbType:           transaction.Type,
				amount:           transaction.Amount,
				currency:         currency,
				localDay:         importDuplicateLocalDay(transaction.TransactionTime/1000, transaction.TimezoneUtcOffset),
				text:             normalizeImportDuplicateText(transaction.Comment),
				relatedAccountId: transaction.RelatedAccountId,
				relatedAmount:    transaction.RelatedAccountAmount,
				categoryId:       transaction.CategoryId,
				hasCategory:      transaction.CategoryId > 0,
			},
		}

		importRows = append(importRows, row)
		importBuckets[key] = append(importBuckets[key], row)
	}

	existingBuckets := make(map[importDuplicateKey][]*importDuplicateExistingRow)

	for _, transaction := range existing {
		if transaction == nil || transaction.Deleted || transaction.Amount == 0 || transaction.Type == models.TRANSACTION_DB_TYPE_TRANSFER_IN {
			continue
		}

		key := importDuplicateKey{accountId: transaction.AccountId, dbType: transaction.Type, amount: transaction.Amount}
		row := &importDuplicateExistingRow{
			transaction: transaction,
			key:         key,
			row: importDuplicateComparable{
				dbType:           transaction.Type,
				amount:           transaction.Amount,
				currency:         accountCurrencies[transaction.AccountId],
				localDay:         importDuplicateLocalDay(transaction.TransactionTime/1000, transaction.TimezoneUtcOffset),
				text:             normalizeImportDuplicateText(transaction.Comment),
				relatedAccountId: transaction.RelatedAccountId,
				relatedAmount:    transaction.RelatedAccountAmount,
				categoryId:       transaction.CategoryId,
				hasCategory:      transaction.CategoryId > 0,
			},
		}

		existingBuckets[key] = append(existingBuckets[key], row)
	}

	for _, rows := range existingBuckets {
		sort.Slice(rows, func(i, j int) bool {
			if rows[i].row.localDay != rows[j].row.localDay {
				return rows[i].row.localDay < rows[j].row.localDay
			}

			return rows[i].transaction.TransactionId < rows[j].transaction.TransactionId
		})
	}

	// Existing ledger matches: binary search the bounded day window instead of
	// scanning the whole bucket for every parsed row.
	for _, row := range importRows {
		review := reviews[row.index]
		bucket := existingBuckets[row.key]

		if len(bucket) < 1 {
			continue
		}

		start := sort.Search(len(bucket), func(i int) bool { return bucket[i].row.localDay >= row.row.localDay-1 })
		comparisons := 0

		for i := start; i < len(bucket); i++ {
			if bucket[i].row.localDay > row.row.localDay+1 {
				break
			}

			if comparisons >= options.MaxComparisonsPerRow {
				review.Truncated = true
				break
			}

			comparisons++

			decision := compareImportDuplicateRows(row.row, bucket[i].row)

			if !decision.match {
				continue
			}

			if len(review.Matches) >= options.MaxMatchesPerRow {
				review.Truncated = true
				break
			}

			confidence := models.ImportDuplicateConfidenceProbable

			if decision.exact {
				confidence = models.ImportDuplicateConfidenceExact
			}

			match := &models.ImportDuplicateMatch{
				Source:               models.ImportDuplicateSourceExisting,
				Confidence:           confidence,
				Reasons:              decision.reasons,
				TransactionId:        bucket[i].transaction.TransactionId,
				Time:                 bucket[i].transaction.TransactionTime / 1000,
				UtcOffset:            bucket[i].transaction.TimezoneUtcOffset,
				AccountId:            bucket[i].transaction.AccountId,
				DestinationAccountId: bucket[i].transaction.RelatedAccountId,
				SourceAmount:         bucket[i].transaction.Amount,
				DestinationAmount:    bucket[i].transaction.RelatedAccountAmount,
				Comment:              bucket[i].transaction.Comment,
			}

			if transactionType, err := bucket[i].transaction.Type.ToTransactionType(); err == nil {
				match.Type = transactionType
			}

			review.Matches = append(review.Matches, match)
		}
	}

	// In-file matches: only rows with the same account, type and amount are
	// compared, and only within one local day. Per-row comparison and match caps
	// keep a huge file of identical purchases linear.
	for _, rows := range importBuckets {
		if len(rows) < 2 {
			continue
		}

		sort.Slice(rows, func(i, j int) bool {
			if rows[i].row.localDay != rows[j].row.localDay {
				return rows[i].row.localDay < rows[j].row.localDay
			}

			return rows[i].index < rows[j].index
		})

		for i := 0; i < len(rows); i++ {
			comparisons := 0

			for j := i + 1; j < len(rows); j++ {
				if rows[j].row.localDay > rows[i].row.localDay+1 {
					break
				}

				if comparisons >= options.MaxComparisonsPerRow {
					reviews[rows[i].index].Truncated = true
					break
				}

				comparisons++
				decision := compareImportDuplicateRows(rows[i].row, rows[j].row)

				if !decision.match {
					continue
				}

				confidence := models.ImportDuplicateConfidenceProbable

				if decision.exact {
					confidence = models.ImportDuplicateConfidenceExact
				}

				addBatchImportDuplicateMatch(reviews, rows[i], rows[j], confidence, decision.reasons, options.MaxMatchesPerRow)
				addBatchImportDuplicateMatch(reviews, rows[j], rows[i], confidence, decision.reasons, options.MaxMatchesPerRow)
			}
		}
	}

	sortImportDuplicateReviews(reviews)

	for _, review := range reviews {
		hasExisting := false
		hasBatch := false

		for _, match := range review.Matches {
			if match.Source == models.ImportDuplicateSourceExisting {
				hasExisting = true
			} else if match.Source == models.ImportDuplicateSourceBatch {
				hasBatch = true
			}

			if match.Confidence == models.ImportDuplicateConfidenceExact {
				summary.ExactMatchCount++
			} else {
				summary.ProbableMatchCount++
			}
		}

		if hasExisting {
			summary.RowsWithExistingMatch++
		}

		if hasBatch {
			summary.RowsWithBatchMatch++
		}

		if hasExisting || hasBatch {
			summary.RowsWithMatches++
		}

		if review.Truncated {
			summary.Truncated = true
		}
	}

	if summary.ExistingScanTruncated {
		summary.Truncated = true
	}

	return reviews, summary
}

func addBatchImportDuplicateMatch(reviews []*models.ImportDuplicateReview, target *importDuplicateImportRow, other *importDuplicateImportRow, confidence string, reasons []string, maxMatches int) {
	review := reviews[target.index]

	if len(review.Matches) >= maxMatches {
		review.Truncated = true
		return
	}

	match := &models.ImportDuplicateMatch{
		Source:               models.ImportDuplicateSourceBatch,
		Confidence:           confidence,
		Reasons:              reasons,
		BatchIndex:           int32(other.index),
		Time:                 other.transaction.TransactionTime / 1000,
		UtcOffset:            other.transaction.TimezoneUtcOffset,
		AccountId:            other.transaction.AccountId,
		DestinationAccountId: other.transaction.RelatedAccountId,
		SourceAmount:         other.transaction.Amount,
		DestinationAmount:    other.transaction.RelatedAccountAmount,
		Comment:              other.transaction.Comment,
	}

	if transactionType, err := other.transaction.Type.ToTransactionType(); err == nil {
		match.Type = transactionType
	}

	review.Matches = append(review.Matches, match)
}

func sortImportDuplicateReviews(reviews []*models.ImportDuplicateReview) {
	for _, review := range reviews {
		sort.SliceStable(review.Matches, func(i, j int) bool {
			if review.Matches[i].Confidence != review.Matches[j].Confidence {
				return review.Matches[i].Confidence == models.ImportDuplicateConfidenceExact
			}

			return review.Matches[i].Source < review.Matches[j].Source
		})
	}
}

func compareImportDuplicateRows(a importDuplicateComparable, b importDuplicateComparable) importDuplicateDecision {
	if a.dbType != b.dbType || a.amount != b.amount {
		return importDuplicateDecision{}
	}

	if a.currency != "" && b.currency != "" && a.currency != b.currency {
		return importDuplicateDecision{}
	}

	dayDiff := a.localDay - b.localDay

	if dayDiff < 0 {
		dayDiff = -dayDiff
	}

	if dayDiff > 1 {
		return importDuplicateDecision{}
	}

	reasons := make([]string, 0, 3)
	reasons = append(reasons, "Same account, type and signed amount")

	commentExact := false
	commentUncertain := false

	if a.text == "" && b.text == "" {
		commentExact = true
		reasons = append(reasons, "Neither row has a description")
	} else if a.text == b.text {
		commentExact = true
		reasons = append(reasons, "Description matches")
	} else if a.text == "" || b.text == "" {
		commentUncertain = true
		reasons = append(reasons, "Only one row has a description")
	} else if importDuplicateTextSimilar(a.text, b.text) {
		commentUncertain = true
		reasons = append(reasons, "Descriptions are similar")
	} else {
		// Clearly different descriptions on the same amount are kept apart so
		// legitimate repeated purchases are not reported as duplicates.
		return importDuplicateDecision{}
	}

	if dayDiff == 0 {
		reasons = append(reasons, "Same local date")
	} else {
		reasons = append(reasons, "Local dates differ by one day")
	}

	transferMismatch := false

	if a.dbType == models.TRANSACTION_DB_TYPE_TRANSFER_OUT || a.dbType == models.TRANSACTION_DB_TYPE_TRANSFER_IN {
		if a.relatedAccountId != b.relatedAccountId {
			return importDuplicateDecision{}
		}

		if a.relatedAmount != b.relatedAmount {
			transferMismatch = true
			reasons = append(reasons, "Transfer destination account matches but receiving amount differs")
		} else {
			reasons = append(reasons, "Transfer destination account and receiving amount match")
		}
	}

	categoryMismatch := a.hasCategory && b.hasCategory && a.categoryId != b.categoryId

	if categoryMismatch {
		reasons = append(reasons, "Categories differ")
	}

	exact := dayDiff == 0 && commentExact && !commentUncertain && !transferMismatch && !categoryMismatch

	return importDuplicateDecision{
		match:   true,
		exact:   exact,
		reasons: reasons,
	}
}

func importDuplicateLocalDay(unixTime int64, utcOffset int16) int64 {
	shifted := unixTime + int64(utcOffset)*60

	day := shifted / secondsPerDay

	if shifted < 0 && shifted%secondsPerDay != 0 {
		day--
	}

	return day
}

func normalizeImportDuplicateText(text string) string {
	fields := strings.Fields(strings.ToLower(text))
	return strings.Join(fields, " ")
}

func importDuplicateTextSimilar(a string, b string) bool {
	if a == "" || b == "" {
		return false
	}

	if strings.Contains(a, b) || strings.Contains(b, a) {
		return true
	}

	aTokens := importDuplicateTokens(a)
	bTokens := importDuplicateTokens(b)

	if len(aTokens) < 1 || len(bTokens) < 1 {
		return false
	}

	shared := 0
	seen := make(map[string]bool, len(aTokens))

	for _, token := range aTokens {
		seen[token] = true
	}

	for _, token := range bTokens {
		if seen[token] {
			shared++
		}
	}

	union := len(aTokens) + len(bTokens) - shared

	return union > 0 && shared*2 >= union
}

func importDuplicateTokens(text string) []string {
	var builder strings.Builder

	for _, r := range text {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			builder.WriteRune(r)
		} else {
			builder.WriteRune(' ')
		}
	}

	return strings.Fields(builder.String())
}
