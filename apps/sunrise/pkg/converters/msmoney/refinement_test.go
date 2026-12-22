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

func TestSameCurrencySourceAmountDisambiguation(t *testing.T) {
	now := time.Now()
	row := &microsoftMoneyTransactionRow{Handle: 1, Account: 1, Link: 2, Amount: -10001, Time: now}
	matches := map[[2]int64][]transferCounterpart{{2, 1}: {{amount: 10001, time: now}, {amount: 10002, time: now}}}
	if c := matchTransferCounterpart(row, nil, matches, true); c == nil || c.amount != 10001 {
		t.Fatalf("expected unique exact match: %v", c)
	}
	if c := matchTransferCounterpart(row, nil, matches, false); c != nil {
		t.Fatalf("cross-currency amount guessed: %v", c)
	}
	row.Memo = "other"
	matches[[2]int64{2, 1}][1].memo = "other"
	if c := matchTransferCounterpart(row, nil, matches, true); c != nil {
		t.Fatalf("contradictory evidence: %v", c)
	}
	row.Memo = ""
	matches[[2]int64{2, 1}][1].amount = 10001
	if c := matchTransferCounterpart(row, nil, matches, true); c != nil {
		t.Fatalf("ambiguous exact match: %v", c)
	}
}
func TestMissingTransactionFieldsAccountedFor(t *testing.T) {
	now := time.Now()
	rows := []*microsoftMoneyTransactionRow{{Account: 1, Amount: -1000, Time: now}, {Handle: 1, Account: 1, AmountUnreadable: true, Time: now}, {Handle: 2, Account: 1, Time: now}}
	transactions, skipped := flattenMicrosoftMoneyTransactions(rows, nil, nil, map[int64]*microsoftMoneyAccount{1: {Name: "Checking", Currency: "USD"}}, nil, nil)
	if len(transactions) != 0 || skipped.NoSourceHandle != 1 || skipped.UnreadableAmount != 1 || skipped.NoAmount != 1 || skipped.Total() != 3 {
		t.Fatalf("incorrect row accounting: %+v", skipped)
	}
}

func TestConflictingSplitLinksDoNotChooseParent(t *testing.T) {
	parents, invalid := map[int64]bool{}, map[int64]bool{}
	children := map[int64]int64{}
	if !registerSplitLink(parents, children, invalid, 100, 101) {
		t.Fatal("valid link rejected")
	}
	if registerSplitLink(parents, children, invalid, 200, 101) {
		t.Fatal("conflicting link accepted")
	}
	if !isSplitChild(children, 101) || children[101] != 0 || !invalid[100] || !invalid[200] {
		t.Fatalf("ambiguous parent not preserved: %+v %+v", children, invalid)
	}
	if registerSplitLink(parents, children, invalid, 100, 101) || children[101] != 0 {
		t.Fatal("later link overrode ambiguity")
	}
}
