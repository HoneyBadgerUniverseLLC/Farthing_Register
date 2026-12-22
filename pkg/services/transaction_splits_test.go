// SPDX-FileCopyrightText: 2020-2026 Honey Badger Universe LLC
// SPDX-License-Identifier: GPL-3.0-or-later

package services

import (
	"math"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/James-HoneyBadger/honey-ledger/pkg/datastore"
	"github.com/James-HoneyBadger/honey-ledger/pkg/errs"
	"github.com/James-HoneyBadger/honey-ledger/pkg/models"
)

func TestNormalizeTransactionSplits(t *testing.T) {
	t.Run("trims names and keeps amounts", func(t *testing.T) {
		normalized, err := normalizeTransactionSplits([]models.TransactionSplitRequestItem{
			{PersonName: "  Alice  ", Amount: 1200},
			{PersonName: "Bob", Amount: 800},
		})

		assert.Nil(t, err)
		assert.Equal(t, []models.TransactionSplitRequestItem{
			{PersonName: "Alice", Amount: 1200},
			{PersonName: "Bob", Amount: 800},
		}, normalized)
	})

	rejected := map[string][]models.TransactionSplitRequestItem{
		"empty name":       {{PersonName: "   ", Amount: 100}},
		"oversized name":   {{PersonName: string(make([]rune, models.TransactionSplitMaxPersonNameLength+1)), Amount: 100}},
		"zero amount":      {{PersonName: "Alice", Amount: 0}},
		"negative amount":  {{PersonName: "Alice", Amount: -100}},
		"duplicate names":  {{PersonName: "Alice", Amount: 100}, {PersonName: " alice ", Amount: 100}},
		"too many entries": manySplitItems(models.TransactionSplitMaxCount + 1),
	}

	for name, items := range rejected {
		t.Run("rejects "+name, func(t *testing.T) {
			_, err := normalizeTransactionSplits(items)
			assert.NotNil(t, err)
		})
	}
}

func TestSummarizeSharedExpenses(t *testing.T) {
	splits := []*models.TransactionSplit{
		{TransactionId: 1, PersonName: "Alice", Currency: "USD", Amount: 500, Direction: models.SPLIT_DIRECTION_THEY_OWE_ME, CreatedUnixTime: 100},
		{TransactionId: 2, PersonName: "Alice", Currency: "USD", Amount: 250, Direction: models.SPLIT_DIRECTION_THEY_OWE_ME, CreatedUnixTime: 300},
		{TransactionId: 3, PersonName: "Bob", Currency: "USD", Amount: 900, Direction: models.SPLIT_DIRECTION_THEY_OWE_ME, CreatedUnixTime: 200},
		{TransactionId: 4, PersonName: "Alice", Currency: "EUR", Amount: 100, Direction: models.SPLIT_DIRECTION_THEY_OWE_ME, CreatedUnixTime: 400},
		// Deleted transaction: must not count.
		{TransactionId: 5, PersonName: "Carol", Currency: "USD", Amount: 700, Direction: models.SPLIT_DIRECTION_THEY_OWE_ME, CreatedUnixTime: 500},
	}

	summary, err := summarizeSharedExpenses(splits, nil, map[int64]bool{5: true})
	assert.NoError(t, err)

	assert.Len(t, summary, 3)

	// Sorted by currency, then by amount descending.
	assert.Equal(t, "Alice", summary[0].PersonName)
	assert.Equal(t, "EUR", summary[0].Currency)
	assert.Equal(t, int64(100), summary[0].Total)

	assert.Equal(t, "Bob", summary[1].PersonName)
	assert.Equal(t, "USD", summary[1].Currency)
	assert.Equal(t, int64(900), summary[1].Total)

	assert.Equal(t, "Alice", summary[2].PersonName)
	assert.Equal(t, int64(750), summary[2].Total)
	assert.Equal(t, int32(2), summary[2].EntryCount)
	assert.Equal(t, int64(300), summary[2].LastTime)
	assert.Equal(t, int64(750), summary[2].OwedToMe)
	assert.Equal(t, int64(0), summary[2].IOwe)
}

func TestSummarizeSharedExpensesNetsDirectionsAndSettlements(t *testing.T) {
	splits := []*models.TransactionSplit{
		{TransactionId: 1, PersonName: "Priya", Currency: "USD", Amount: 5000, Direction: models.SPLIT_DIRECTION_THEY_OWE_ME, CreatedUnixTime: 100},
		{TransactionId: 2, PersonName: "Priya", Currency: "USD", Amount: 2000, Direction: models.SPLIT_DIRECTION_I_OWE_THEM, CreatedUnixTime: 200},
	}

	settlements := []*models.SharedExpenseSettlement{
		{PersonName: "Priya", Currency: "USD", Amount: 1000, CreatedUnixTime: 300},
	}

	summary, err := summarizeSharedExpenses(splits, settlements, nil)
	assert.NoError(t, err)

	assert.Len(t, summary, 1)
	assert.Equal(t, int64(5000), summary[0].OwedToMe)
	assert.Equal(t, int64(2000), summary[0].IOwe)
	assert.Equal(t, int64(1000), summary[0].Settled)
	assert.Equal(t, int64(2000), summary[0].Total, "owed to me minus I owe minus settlements")
	assert.Equal(t, int64(300), summary[0].LastTime)
}

func TestSummarizeSharedExpensesHidesSettledPeople(t *testing.T) {
	splits := []*models.TransactionSplit{
		{TransactionId: 1, PersonName: "Sam", Currency: "USD", Amount: 3000, Direction: models.SPLIT_DIRECTION_THEY_OWE_ME, CreatedUnixTime: 100},
	}

	settlements := []*models.SharedExpenseSettlement{
		{PersonName: "Sam", Currency: "USD", Amount: 3000},
	}

	summary, err := summarizeSharedExpenses(splits, settlements, nil)
	assert.NoError(t, err)
	assert.Empty(t, summary, "a fully settled person needs no tracking")
}

func TestSummarizeSharedExpensesKeepsDebtsOwedByUser(t *testing.T) {
	splits := []*models.TransactionSplit{
		{TransactionId: 1, PersonName: "Ines", Currency: "USD", Amount: 4200, Direction: models.SPLIT_DIRECTION_I_OWE_THEM, CreatedUnixTime: 100},
	}

	summary, err := summarizeSharedExpenses(splits, nil, nil)
	assert.NoError(t, err)

	assert.Len(t, summary, 1)
	assert.Equal(t, int64(-4200), summary[0].Total, "negative means the user owes the person")
}

func TestSummarizeSharedExpensesWithoutSplits(t *testing.T) {
	summary, err := summarizeSharedExpenses(nil, nil, nil)
	assert.NoError(t, err)
	assert.Empty(t, summary)
}

func manySplitItems(count int) []models.TransactionSplitRequestItem {
	items := make([]models.TransactionSplitRequestItem, 0, count)

	for i := 0; i < count; i++ {
		items = append(items, models.TransactionSplitRequestItem{
			PersonName: "person" + string(rune('a'+i)),
			Amount:     100,
		})
	}

	return items
}

func TestBuildSharedTransactionSubCondition(t *testing.T) {
	service := &TransactionService{}

	t.Run("shared keeps split transactions only", func(t *testing.T) {
		condition, params := service.buildSharedTransactionSubCondition(7, models.TRANSACTION_SHARED_FILTER_SHARED)

		assert.Contains(t, condition, "IN (SELECT transaction_id FROM transaction_split")
		assert.NotContains(t, condition, "NOT IN")
		assert.Equal(t, []any{int64(7)}, params)
	})

	t.Run("unshared excludes split transactions", func(t *testing.T) {
		condition, params := service.buildSharedTransactionSubCondition(7, models.TRANSACTION_SHARED_FILTER_UNSHARED)

		assert.Contains(t, condition, "NOT IN (SELECT transaction_id FROM transaction_split")
		assert.Equal(t, []any{int64(7)}, params)
	})

	t.Run("no filter adds no condition", func(t *testing.T) {
		condition, params := service.buildSharedTransactionSubCondition(7, "")

		assert.Empty(t, condition)
		assert.Empty(t, params)
	})
}

func TestSplitAmountsWithinTransactionExact(t *testing.T) {
	cases := []struct {
		cost    int64
		amounts []int64
		want    bool
	}{
		{100, []int64{50, 50}, true},
		{100, []int64{50, 51}, false},
		{-100, []int64{100}, true},
		{100, []int64{math.MaxInt64, math.MaxInt64}, false},
		{math.MinInt64, []int64{math.MaxInt64, 1}, true},
		{math.MinInt64, []int64{math.MaxInt64, 2}, false},
		{9007199254740993, []int64{9007199254740993}, true},
		{100, []int64{-1}, false},
	}
	for _, c := range cases {
		rows := make([]models.TransactionSplitRequestItem, 0, len(c.amounts))
		for _, a := range c.amounts {
			rows = append(rows, models.TransactionSplitRequestItem{Amount: a})
		}
		assert.Equal(t, c.want, splitAmountsWithinTransaction(c.cost, rows), "%+v", c)
	}
}

func TestSharedExpenseExactSummaryRejectsUnsafeTotals(t *testing.T) {
	splits := []*models.TransactionSplit{
		{PersonName: "A", Currency: "USD", Amount: math.MaxInt64, Direction: models.SPLIT_DIRECTION_THEY_OWE_ME},
		{PersonName: "A", Currency: "USD", Amount: 1, Direction: models.SPLIT_DIRECTION_THEY_OWE_ME},
	}
	summary, err := summarizeSharedExpenses(splits, nil, nil)
	assert.ErrorIs(t, err, errs.ErrSharedExpenseTotalOutOfRange)
	assert.Nil(t, summary)
	// Exact signed settlements cancel even when an intermediate exceeds int64.
	settlements := []*models.SharedExpenseSettlement{
		{PersonName: "A", Currency: "USD", Amount: math.MaxInt64},
		{PersonName: "A", Currency: "USD", Amount: 1},
		{PersonName: "A", Currency: "USD", Amount: math.MinInt64},
	}
	summary, err = summarizeSharedExpenses(nil, settlements, nil)
	assert.NoError(t, err)
	assert.Empty(t, summary)
}
func TestSharedExpenseParentIntegrity(t *testing.T) {
	parents := []*models.Transaction{{TransactionId: 1, Deleted: false}, {TransactionId: 2, Deleted: true}}
	held, err := checkSharedExpenseParents([]int64{1, 2}, parents)
	assert.NoError(t, err)
	assert.Equal(t, map[int64]bool{1: false, 2: true}, held)
	_, err = checkSharedExpenseParents([]int64{1, 2, 3}, parents)
	assert.ErrorIs(t, err, errs.ErrSharedExpenseParentMissing)
}

func TestSharedExpenseSQLiteIntegrity(t *testing.T) {
	env := newTransactionInvariantEnvironment(t, "USD", "USD")
	require.NoError(t, datastore.Container.UserDataStore.SyncStructs(new(models.TransactionSplit), new(models.SharedExpenseSettlement)))
	expense, err := env.createExpense(1000)
	require.NoError(t, err)
	req := &models.TransactionSplitUpdateRequest{TransactionId: expense.TransactionId, Splits: []models.TransactionSplitRequestItem{{PersonName: "Alice", Amount: 400}}}
	_, err = TransactionSplits.SetTransactionSplits(env.ctx, env.uid, req)
	require.NoError(t, err)
	req.Splits = []models.TransactionSplitRequestItem{{PersonName: "Alice", Amount: math.MaxInt64}, {PersonName: "Bob", Amount: math.MaxInt64}}
	_, err = TransactionSplits.SetTransactionSplits(env.ctx, env.uid, req)
	require.ErrorIs(t, err, errs.ErrTransactionSplitTotalAmountExceeded)
	saved, err := TransactionSplits.GetTransactionSplits(env.ctx, env.uid, expense.TransactionId)
	require.NoError(t, err)
	require.Len(t, saved.Splits, 1)
	assert.Equal(t, int64(400), saved.Splits[0].Amount)
	summary, err := TransactionSplits.GetSharedExpenseSummary(env.ctx, env.uid)
	require.NoError(t, err)
	require.Len(t, summary, 1)
	assert.Equal(t, int64(400), summary[0].Total)
	assert.Equal(t, int64(-1000), env.accountBalance(env.accountA))
	session := datastore.Container.UserDataStore.Choose(env.uid).NewSession(env.ctx)
	_, err = session.Insert(&models.TransactionSplit{SplitId: 1, Uid: env.uid, TransactionId: 999, PersonName: "Ghost", Currency: "USD", Amount: 123, Direction: models.SPLIT_DIRECTION_THEY_OWE_ME})
	session.Close()
	require.NoError(t, err)
	_, err = TransactionSplits.GetSharedExpenseSummary(env.ctx, env.uid)
	require.ErrorIs(t, err, errs.ErrSharedExpenseParentMissing)
}
