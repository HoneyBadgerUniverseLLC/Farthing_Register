// SPDX-FileCopyrightText: 2020-2026 Honey Badger Universe LLC
// SPDX-License-Identifier: GPL-3.0-or-later

package services

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/James-HoneyBadger/honey-ledger/pkg/core"
	"github.com/James-HoneyBadger/honey-ledger/pkg/datastore"
	"github.com/James-HoneyBadger/honey-ledger/pkg/errs"
	"github.com/James-HoneyBadger/honey-ledger/pkg/models"
	"github.com/James-HoneyBadger/honey-ledger/pkg/utils"
)

const importReviewDay = int64(24 * 60 * 60)

var importReviewBaseTime = time.Date(2024, 1, 10, 12, 0, 0, 0, time.UTC).Unix()

func importReviewImported(accountId int64, dbType models.TransactionDbType, amount int64, unixTime int64, utcOffset int16, comment string) *models.ImportTransaction {
	return &models.ImportTransaction{
		Transaction: &models.Transaction{
			Type:              dbType,
			AccountId:         accountId,
			Amount:            amount,
			TransactionTime:   utils.GetMinTransactionTimeFromUnixTime(unixTime),
			TimezoneUtcOffset: utcOffset,
			Comment:           comment,
		},
		OriginalSourceAccountCurrency: "USD",
	}
}

func importReviewExisting(id int64, accountId int64, dbType models.TransactionDbType, amount int64, unixTime int64, utcOffset int16, comment string) *models.Transaction {
	return &models.Transaction{
		TransactionId:     id,
		Type:              dbType,
		AccountId:         accountId,
		Amount:            amount,
		TransactionTime:   utils.GetMinTransactionTimeFromUnixTime(unixTime),
		TimezoneUtcOffset: utcOffset,
		Comment:           comment,
	}
}

func TestReviewImportDuplicatesExactExistingMatch(t *testing.T) {
	imported := models.ImportedTransactionSlice{
		importReviewImported(10, models.TRANSACTION_DB_TYPE_EXPENSE, 1250, importReviewBaseTime, 0, "Coffee Shop"),
	}
	existing := []*models.Transaction{
		importReviewExisting(101, 10, models.TRANSACTION_DB_TYPE_EXPENSE, 1250, importReviewBaseTime, 0, "Coffee Shop"),
	}

	reviews, summary := ReviewImportDuplicates(imported, existing, map[int64]string{10: "USD"}, DefaultImportDuplicateOptions())

	require.Len(t, reviews, 1)
	require.Len(t, reviews[0].Matches, 1)
	match := reviews[0].Matches[0]
	assert.Equal(t, models.ImportDuplicateSourceExisting, match.Source)
	assert.Equal(t, models.ImportDuplicateConfidenceExact, match.Confidence)
	assert.Equal(t, int64(101), match.TransactionId)
	assert.Contains(t, match.Reasons, "Same local date")
	assert.Contains(t, match.Reasons, "Description matches")
	assert.Equal(t, int32(1), summary.RowsWithMatches)
	assert.Equal(t, int32(1), summary.ExactMatchCount)

	// The review is read-only: it must not rewrite the existing row or the
	// imported row.
	assert.Equal(t, "Coffee Shop", existing[0].Comment)
	assert.Equal(t, int64(1250), existing[0].Amount)
	assert.Equal(t, "Coffee Shop", imported[0].Comment)
}

func TestReviewImportDuplicatesBoundaries(t *testing.T) {
	testCases := []struct {
		name         string
		imported     *models.ImportTransaction
		existing     *models.Transaction
		currencies   map[int64]string
		expectMatch  bool
		expectConfid string
	}{
		{
			name:         "same-day identical twin is flagged for review, not assumed identical",
			imported:     importReviewImported(10, models.TRANSACTION_DB_TYPE_EXPENSE, 1250, importReviewBaseTime, 0, "Coffee Shop"),
			existing:     importReviewExisting(1, 10, models.TRANSACTION_DB_TYPE_EXPENSE, 1250, importReviewBaseTime, 0, "Coffee Shop"),
			currencies:   map[int64]string{10: "USD"},
			expectMatch:  true,
			expectConfid: models.ImportDuplicateConfidenceExact,
		},
		{
			name:        "different account is not a match",
			imported:    importReviewImported(10, models.TRANSACTION_DB_TYPE_EXPENSE, 1250, importReviewBaseTime, 0, "Coffee Shop"),
			existing:    importReviewExisting(1, 11, models.TRANSACTION_DB_TYPE_EXPENSE, 1250, importReviewBaseTime, 0, "Coffee Shop"),
			currencies:  map[int64]string{10: "USD", 11: "USD"},
			expectMatch: false,
		},
		{
			name:        "different currency is not a match",
			imported:    importReviewImported(10, models.TRANSACTION_DB_TYPE_EXPENSE, 1250, importReviewBaseTime, 0, "Coffee Shop"),
			existing:    importReviewExisting(1, 10, models.TRANSACTION_DB_TYPE_EXPENSE, 1250, importReviewBaseTime, 0, "Coffee Shop"),
			currencies:  map[int64]string{10: "EUR"},
			expectMatch: false,
		},
		{
			name:        "different type is not a match",
			imported:    importReviewImported(10, models.TRANSACTION_DB_TYPE_INCOME, 1250, importReviewBaseTime, 0, "Coffee Shop"),
			existing:    importReviewExisting(1, 10, models.TRANSACTION_DB_TYPE_EXPENSE, 1250, importReviewBaseTime, 0, "Coffee Shop"),
			currencies:  map[int64]string{10: "USD"},
			expectMatch: false,
		},
		{
			name:        "opposite signed amount is not a match",
			imported:    importReviewImported(10, models.TRANSACTION_DB_TYPE_EXPENSE, -1250, importReviewBaseTime, 0, "Coffee Shop"),
			existing:    importReviewExisting(1, 10, models.TRANSACTION_DB_TYPE_EXPENSE, 1250, importReviewBaseTime, 0, "Coffee Shop"),
			currencies:  map[int64]string{10: "USD"},
			expectMatch: false,
		},
		{
			name:        "clearly different description is not a match",
			imported:    importReviewImported(10, models.TRANSACTION_DB_TYPE_EXPENSE, 1250, importReviewBaseTime, 0, "Coffee Shop"),
			existing:    importReviewExisting(1, 10, models.TRANSACTION_DB_TYPE_EXPENSE, 1250, importReviewBaseTime, 0, "Gym Membership"),
			currencies:  map[int64]string{10: "USD"},
			expectMatch: false,
		},
		{
			name:        "more than one day apart is not a match",
			imported:    importReviewImported(10, models.TRANSACTION_DB_TYPE_EXPENSE, 1250, importReviewBaseTime, 0, "Coffee Shop"),
			existing:    importReviewExisting(1, 10, models.TRANSACTION_DB_TYPE_EXPENSE, 1250, importReviewBaseTime+2*importReviewDay, 0, "Coffee Shop"),
			currencies:  map[int64]string{10: "USD"},
			expectMatch: false,
		},
		{
			name:         "one day apart is a probable match",
			imported:     importReviewImported(10, models.TRANSACTION_DB_TYPE_EXPENSE, 1250, importReviewBaseTime, 0, "Coffee Shop"),
			existing:     importReviewExisting(1, 10, models.TRANSACTION_DB_TYPE_EXPENSE, 1250, importReviewBaseTime+importReviewDay, 0, "Coffee Shop"),
			currencies:   map[int64]string{10: "USD"},
			expectMatch:  true,
			expectConfid: models.ImportDuplicateConfidenceProbable,
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			reviews, summary := ReviewImportDuplicates(
				models.ImportedTransactionSlice{testCase.imported},
				[]*models.Transaction{testCase.existing},
				testCase.currencies,
				DefaultImportDuplicateOptions(),
			)

			require.Len(t, reviews, 1)

			if !testCase.expectMatch {
				assert.Empty(t, reviews[0].Matches)
				assert.Equal(t, int32(0), summary.RowsWithMatches)
				return
			}

			require.Len(t, reviews[0].Matches, 1)
			assert.Equal(t, testCase.expectConfid, reviews[0].Matches[0].Confidence)
			assert.NotEmpty(t, reviews[0].Matches[0].Reasons)
		})
	}
}

func TestReviewImportDuplicatesTimeZoneDayBoundary(t *testing.T) {
	instant := time.Date(2024, 1, 2, 4, 30, 0, 0, time.UTC).Unix()

	imported := models.ImportedTransactionSlice{
		importReviewImported(10, models.TRANSACTION_DB_TYPE_EXPENSE, 1250, instant, -300, "Coffee Shop"),
	}
	existing := []*models.Transaction{
		importReviewExisting(1, 10, models.TRANSACTION_DB_TYPE_EXPENSE, 1250, instant, 600, "Coffee Shop"),
	}

	reviews, _ := ReviewImportDuplicates(imported, existing, map[int64]string{10: "USD"}, DefaultImportDuplicateOptions())

	require.Len(t, reviews[0].Matches, 1)
	assert.Equal(t, models.ImportDuplicateConfidenceProbable, reviews[0].Matches[0].Confidence)
	assert.Contains(t, reviews[0].Matches[0].Reasons, "Local dates differ by one day")
}

func TestReviewImportDuplicatesTransferDirectionAndAmounts(t *testing.T) {
	imported := importReviewImported(10, models.TRANSACTION_DB_TYPE_TRANSFER_OUT, 5000, importReviewBaseTime, 0, "")
	imported.RelatedAccountId = 20
	imported.RelatedAccountAmount = 5000

	existingMatch := importReviewExisting(1, 10, models.TRANSACTION_DB_TYPE_TRANSFER_OUT, 5000, importReviewBaseTime, 0, "")
	existingMatch.RelatedAccountId = 20
	existingMatch.RelatedAccountAmount = 5000

	existingReceivingSide := importReviewExisting(2, 20, models.TRANSACTION_DB_TYPE_TRANSFER_IN, 5000, importReviewBaseTime, 0, "")
	existingReceivingSide.RelatedAccountId = 10
	existingReceivingSide.RelatedAccountAmount = 5000

	existingWrongDestination := importReviewExisting(3, 10, models.TRANSACTION_DB_TYPE_TRANSFER_OUT, 5000, importReviewBaseTime, 0, "")
	existingWrongDestination.RelatedAccountId = 30
	existingWrongDestination.RelatedAccountAmount = 5000

	existingDifferentReceivingAmount := importReviewExisting(4, 10, models.TRANSACTION_DB_TYPE_TRANSFER_OUT, 5000, importReviewBaseTime, 0, "")
	existingDifferentReceivingAmount.RelatedAccountId = 20
	existingDifferentReceivingAmount.RelatedAccountAmount = 6000

	reviews, _ := ReviewImportDuplicates(
		models.ImportedTransactionSlice{imported},
		[]*models.Transaction{existingMatch, existingReceivingSide, existingWrongDestination, existingDifferentReceivingAmount},
		map[int64]string{10: "USD", 20: "USD", 30: "USD"},
		DefaultImportDuplicateOptions(),
	)

	require.Len(t, reviews[0].Matches, 2)

	byId := map[int64]*models.ImportDuplicateMatch{}
	for _, match := range reviews[0].Matches {
		byId[match.TransactionId] = match
	}

	require.Contains(t, byId, int64(1))
	assert.Equal(t, models.ImportDuplicateConfidenceExact, byId[1].Confidence)
	assert.Contains(t, byId[1].Reasons, "Transfer destination account and receiving amount match")

	require.Contains(t, byId, int64(4))
	assert.Equal(t, models.ImportDuplicateConfidenceProbable, byId[4].Confidence)
	assert.Contains(t, byId[4].Reasons, "Transfer destination account matches but receiving amount differs")
	assert.NotContains(t, byId, int64(2), "the generated receiving side is not a duplicate")
	assert.NotContains(t, byId, int64(3), "a different destination account is not a duplicate")
}

func TestReviewImportDuplicatesWithinBatch(t *testing.T) {
	first := importReviewImported(10, models.TRANSACTION_DB_TYPE_EXPENSE, 1250, importReviewBaseTime, 0, "Coffee Shop")
	second := importReviewImported(10, models.TRANSACTION_DB_TYPE_EXPENSE, 1250, importReviewBaseTime+3600, 0, "Coffee Shop")
	different := importReviewImported(10, models.TRANSACTION_DB_TYPE_EXPENSE, 1250, importReviewBaseTime+7200, 0, "Gym Membership")
	previousDay := importReviewImported(10, models.TRANSACTION_DB_TYPE_EXPENSE, 1250, importReviewBaseTime-importReviewDay, 0, "Coffee Shop")

	imported := models.ImportedTransactionSlice{first, second, different, previousDay}
	reviews, summary := ReviewImportDuplicates(imported, nil, map[int64]string{10: "USD"}, DefaultImportDuplicateOptions())

	require.Len(t, reviews[0].Matches, 2)
	assert.Equal(t, models.ImportDuplicateSourceBatch, reviews[0].Matches[0].Source)
	assert.Equal(t, int32(1), reviews[0].Matches[0].BatchIndex)
	assert.Equal(t, models.ImportDuplicateConfidenceExact, reviews[0].Matches[0].Confidence)
	assert.Equal(t, int32(3), reviews[0].Matches[1].BatchIndex)
	assert.Equal(t, models.ImportDuplicateConfidenceProbable, reviews[0].Matches[1].Confidence)

	require.Len(t, reviews[1].Matches, 2)
	assert.Equal(t, int32(0), reviews[1].Matches[0].BatchIndex)
	assert.Equal(t, int32(3), reviews[1].Matches[1].BatchIndex)

	assert.Empty(t, reviews[2].Matches, "a different payee with the same amount is not a duplicate")

	require.Len(t, reviews[3].Matches, 2)
	assert.Equal(t, int32(3), summary.RowsWithBatchMatch)
	assert.Equal(t, int32(0), summary.RowsWithExistingMatch)
}

func TestReviewImportDuplicatesCapsMatchesAndReportsTruncation(t *testing.T) {
	imported := []*models.ImportTransaction{
		importReviewImported(10, models.TRANSACTION_DB_TYPE_EXPENSE, 1250, importReviewBaseTime, 0, "Coffee Shop"),
	}
	existing := make([]*models.Transaction, 0, 20)

	for i := 0; i < 20; i++ {
		existing = append(existing, importReviewExisting(int64(i+1), 10, models.TRANSACTION_DB_TYPE_EXPENSE, 1250, importReviewBaseTime, 0, "Coffee Shop"))
	}

	options := DefaultImportDuplicateOptions()
	options.MaxMatchesPerRow = 3
	options.MaxComparisonsPerRow = 8

	reviews, summary := ReviewImportDuplicates(imported, existing, map[int64]string{10: "USD"}, options)

	require.Len(t, reviews[0].Matches, 3)
	assert.True(t, reviews[0].Truncated)
	assert.True(t, summary.Truncated)
	assert.Equal(t, int32(3), summary.ExactMatchCount)
}

func TestReviewImportDuplicatesLargeIdenticalBatchStaysBounded(t *testing.T) {
	const count = 3000

	imported := make(models.ImportedTransactionSlice, 0, count)

	for i := 0; i < count; i++ {
		imported = append(imported, importReviewImported(10, models.TRANSACTION_DB_TYPE_EXPENSE, 1250, importReviewBaseTime, 0, "Daily Coffee"))
	}

	reviews, summary := ReviewImportDuplicates(imported, nil, map[int64]string{10: "USD"}, DefaultImportDuplicateOptions())

	require.Len(t, reviews, count)
	assert.Equal(t, int32(count), summary.RowsWithMatches)
	assert.True(t, summary.Truncated)

	for _, review := range reviews {
		assert.LessOrEqual(t, len(review.Matches), ImportDuplicateDefaultMaxMatchesPerRow)
	}
}

func TestGetImportDuplicateCandidatesIsBoundedAndScoped(t *testing.T) {
	env := newTransactionInvariantEnvironment(t, "USD", "USD")
	otherUid := env.uid + 1

	rows := []*models.Transaction{
		{
			TransactionId:     10001,
			Uid:               env.uid,
			Type:              models.TRANSACTION_DB_TYPE_EXPENSE,
			AccountId:         env.accountA,
			Amount:            1250,
			TransactionTime:   utils.GetMinTransactionTimeFromUnixTime(importReviewBaseTime),
			TimezoneUtcOffset: 0,
			Comment:           "A",
		},
		{
			TransactionId:     10002,
			Uid:               env.uid,
			Type:              models.TRANSACTION_DB_TYPE_EXPENSE,
			AccountId:         env.accountA,
			Amount:            1250,
			TransactionTime:   utils.GetMinTransactionTimeFromUnixTime(importReviewBaseTime + 5*importReviewDay),
			TimezoneUtcOffset: 0,
			Comment:           "A later",
		},
		{
			TransactionId:     10003,
			Uid:               env.uid,
			Type:              models.TRANSACTION_DB_TYPE_EXPENSE,
			AccountId:         env.accountB,
			Amount:            1250,
			TransactionTime:   utils.GetMinTransactionTimeFromUnixTime(importReviewBaseTime + 1),
			TimezoneUtcOffset: 0,
			Comment:           "Other account",
		},
		{
			TransactionId:     10004,
			Uid:               env.uid,
			Type:              models.TRANSACTION_DB_TYPE_TRANSFER_IN,
			AccountId:         env.accountA,
			Amount:            1250,
			TransactionTime:   utils.GetMinTransactionTimeFromUnixTime(importReviewBaseTime + 2),
			TimezoneUtcOffset: 0,
			Comment:           "Receiving side",
		},
		{
			TransactionId:     10005,
			Uid:               otherUid,
			Type:              models.TRANSACTION_DB_TYPE_EXPENSE,
			AccountId:         env.accountA,
			Amount:            1250,
			TransactionTime:   utils.GetMinTransactionTimeFromUnixTime(importReviewBaseTime),
			TimezoneUtcOffset: 0,
			Comment:           "Other user",
		},
		{
			TransactionId:     10006,
			Uid:               env.uid,
			Deleted:           true,
			Type:              models.TRANSACTION_DB_TYPE_EXPENSE,
			AccountId:         env.accountA,
			Amount:            1250,
			TransactionTime:   utils.GetMinTransactionTimeFromUnixTime(importReviewBaseTime + 3),
			TimezoneUtcOffset: 0,
			Comment:           "Deleted",
		},
	}

	_, err := datastore.Container.UserDataStore.Choose(env.uid).NewSession(env.ctx).Insert(rows)
	require.NoError(t, err)

	windowStart := importReviewBaseTime - 10*importReviewDay
	windowEnd := importReviewBaseTime + 10*importReviewDay

	candidates, truncated, err := env.service.GetImportDuplicateCandidates(env.ctx, env.uid, []int64{env.accountA}, windowStart, windowEnd, 100)
	require.NoError(t, err)
	assert.False(t, truncated)
	require.Len(t, candidates, 2)
	ids := []int64{candidates[0].TransactionId, candidates[1].TransactionId}
	assert.ElementsMatch(t, []int64{10001, 10002}, ids)

	limited, truncated, err := env.service.GetImportDuplicateCandidates(env.ctx, env.uid, []int64{env.accountA}, windowStart, windowEnd, 1)
	require.NoError(t, err)
	assert.True(t, truncated)
	assert.Len(t, limited, 1)

	_, _, err = env.service.GetImportDuplicateCandidates(env.ctx, 0, []int64{env.accountA}, windowStart, windowEnd, 100)
	assert.ErrorIs(t, err, errs.ErrUserIdInvalid)
}

func TestImportDuplicateHelpers(t *testing.T) {
	imported := models.ImportedTransactionSlice{
		importReviewImported(10, models.TRANSACTION_DB_TYPE_EXPENSE, 100, importReviewBaseTime, 0, ""),
		importReviewImported(20, models.TRANSACTION_DB_TYPE_EXPENSE, 100, importReviewBaseTime+10*importReviewDay, 0, ""),
		importReviewImported(10, models.TRANSACTION_DB_TYPE_EXPENSE, 200, importReviewBaseTime, 0, ""),
	}

	assert.Equal(t, []int64{10, 20}, ImportDuplicateAccountIds(imported))

	minUnix, maxUnix, ok := ImportDuplicateQueryRange(imported)
	assert.True(t, ok)
	assert.Equal(t, importReviewBaseTime-2*importReviewDay, minUnix)
	assert.Equal(t, importReviewBaseTime+12*importReviewDay, maxUnix)

	minUnix, maxUnix, ok = ImportDuplicateQueryRange(nil)
	assert.False(t, ok)
	assert.Zero(t, minUnix)
	assert.Zero(t, maxUnix)

	_ = core.NewNullContext()
}
