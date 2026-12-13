// SPDX-FileCopyrightText: 2020-2026 Honey Badger Universe LLC
// SPDX-License-Identifier: GPL-3.0-or-later

package msmoney

import (
	"math"
	"testing"
	"time"
)

func TestAmbiguousMemoCounterparts(t *testing.T) {
	now := time.Now()
	row := &microsoftMoneyTransactionRow{Handle: 1, Account: 1, Link: 2, Memo: "same", Time: now}
	matches := map[[2]int64][]transferCounterpart{{2, 1}: {{amount: 10000, memo: "same", time: now}, {amount: 20000, memo: "same", time: now}}}
	if n := matchTransferCounterpartAmount(row, nil, matches); n != 0 {
		t.Fatalf("ambiguous match: %d", n)
	}
}
func TestExtremeAmountRounding(t *testing.T) {
	if n := convertMicrosoftMoneyAmount(math.MaxInt64); n != 92233720368547758 {
		t.Fatal(n)
	}
	if n := convertMicrosoftMoneyAmount(math.MinInt64); n != -92233720368547758 {
		t.Fatal(n)
	}
}

func TestExactCurrencyValidation(t *testing.T) {
	report := ValidateTransactions(&ExtractedData{Transactions: []ExtractedTransaction{
		{Currency: "USD", Type: ExtractedTypeIncome, Amount: math.MaxInt64},
		{Currency: "USD", Type: ExtractedTypeIncome, Amount: 2},
		{Currency: "EUR", Type: ExtractedTypeExpense, Amount: 123},
	}})
	if !report.Summary.TotalsUnavailable || len(report.Summary.CurrencyTotals) != 2 || report.Summary.CurrencyTotals[1].Income != "9223372036854775809" || report.Summary.CurrencyTotals[0].Expense != "123" {
		t.Fatalf("%+v", report.Summary)
	}
}

func TestReceivingRowCannotBeReused(t *testing.T) {
	now := time.Now()
	accounts := map[int64]*microsoftMoneyAccount{1: {Name: "A"}, 2: {Name: "B"}}
	rows := []*microsoftMoneyTransactionRow{
		{Handle: 1, Account: 1, Link: 2, Amount: -10000, Time: now},
		{Handle: 2, Account: 1, Link: 2, Amount: -10000, Time: now},
		{Handle: 3, Account: 2, Link: 1, Amount: 10000, Time: now},
	}
	transactions, _ := flattenMicrosoftMoneyTransactions(rows, nil, nil, accounts, nil, nil)
	if len(transactions) != 2 {
		t.Fatalf("count %d", len(transactions))
	}
	for _, tr := range transactions {
		if tr.RelatedAmount != 0 {
			t.Fatal("ambiguous receiving row reused")
		}
	}
}
