// SPDX-FileCopyrightText: 2020-2026 Honey Badger Universe LLC
// SPDX-License-Identifier: GPL-3.0-or-later

package msmoney

import (
	"fmt"
	"math/big"
	"sort"
	"time"
)

// Severity tells how certain a validation finding is.
type Severity string

const (
	// SeverityConfirmed marks a finding computed directly from decoded data,
	// with no interpretation in between.
	SeverityConfirmed Severity = "confirmed"
	// SeverityUncertain marks a finding that depends on an interpretation,
	// such as a heuristic match.
	SeverityUncertain Severity = "uncertain"
	// SeverityInfo marks an observation that is neither an error nor a
	// discrepancy.
	SeverityInfo Severity = "info"
)

// FindingKind names the check that produced a finding.
type FindingKind string

const (
	// FindingDuplicateTransaction marks similar recovered records, not proven economic duplicates.
	FindingDuplicateTransaction FindingKind = "duplicate_transaction"
	FindingRepeatedSourceHandle FindingKind = "repeated_source_handle"
	// FindingTransferAmountFallback marks a transfer whose receiving side
	// could not be matched, so the source amount was used for both sides.
	FindingTransferAmountFallback FindingKind = "transfer_amount_fallback"
	// FindingAccountWithoutTransactions marks an account the file holds that
	// has no transactions after extraction.
	FindingAccountWithoutTransactions FindingKind = "account_without_transactions"
	// FindingOrphanTransferAccount marks a transfer whose receiving account is
	// not among the file's accounts.
	FindingOrphanTransferAccount FindingKind = "orphan_transfer_account"
	// FindingTransferAmountMismatch marks a transfer between two accounts of
	// the same currency whose sides carry different amounts.
	FindingTransferAmountMismatch FindingKind = "transfer_amount_mismatch"
	// FindingSplitTotalMismatch marks a split whose fragments do not add up to
	// the total the parent row stores.
	FindingSplitTotalMismatch FindingKind = "split_total_mismatch"
	FindingSplitIncomplete    FindingKind = "split_incomplete"
	FindingSplitInvalidLinks  FindingKind = "split_invalid_links"
	// FindingSplitBrokenReference marks a split link whose transaction row the
	// file does not hold.
	FindingSplitBrokenReference FindingKind = "split_broken_reference"
)

// Finding is one observation of the validation report. Severity distinguishes
// confirmed findings from uncertain interpretations, so a consumer never
// mistakes one for the other.
type Finding struct {
	Severity Severity
	Kind     FindingKind
	// Account is the account the finding is about.
	Account string
	// TransferAccount is the receiving account of a transfer finding.
	TransferAccount string
	// Time is the transaction date of the finding, when it has one.
	Time time.Time
	// Amount is the transaction amount of the finding, in hundredths, when it
	// has one.
	Amount int64
	// Message explains the finding in words.
	Message string
}

// ValidationReport is the result of validating extracted data. Findings are
// reported, never repaired: the report never invents transactions to make the
// books balance.
type ValidationReport struct {
	Findings []Finding
	// Summary counts and totals the extracted data, for a reconciliation
	// overview. It is calculated from the transactions the file holds, not a
	// Money account balance.
	Summary ValidationSummary
}

// ValidationSummary counts and totals the extracted transactions.
type ValidationSummary struct {
	TransactionCount int
	IncomeCount      int
	ExpenseCount     int
	TransferCount    int
	IncomeTotal      int64
	ExpenseTotal     int64
	// Totals are grouped by source currency. Legacy totals are zero when mixed or too large.
	CurrencyTotals    []CurrencyTotal
	TotalsUnavailable bool
	// Earliest and Latest are the first and last transaction dates, zero when
	// there are no transactions.
	Earliest time.Time
	Latest   time.Time
}

type CurrencyTotal struct {
	Currency string
	Income   string
	Expense  string
}

// IsClean reports whether the validation found nothing worth reporting.
func (r ValidationReport) IsClean() bool {
	return len(r.Findings) == 0
}

// Confirmed returns the findings computed directly from decoded data.
func (r ValidationReport) Confirmed() []Finding {
	return r.withSeverity(SeverityConfirmed)
}

// Uncertain returns the findings that depend on an interpretation.
func (r ValidationReport) Uncertain() []Finding {
	return r.withSeverity(SeverityUncertain)
}

func (r ValidationReport) withSeverity(severity Severity) []Finding {
	findings := make([]Finding, 0, len(r.Findings))

	for _, finding := range r.Findings {
		if finding.Severity == severity {
			findings = append(findings, finding)
		}
	}

	return findings
}

// transactionKey identifies a transaction by the fields that make it
// distinguishable in a statement. A shared key is evidence of similarity,
// not proof of a duplicate economic event.
type transactionKey struct {
	kind             string
	currency         string
	payee            string
	transferCurrency string
	transferAmount   int64
	splitParent      int64
	account          string
	date             string
	amount           int64
	sourceAmount     int64
	category         string
	subCategory      string
	memo             string
	transferTo       string
}

func keyOf(transaction ExtractedTransaction) transactionKey {
	return transactionKey{
		kind:             transaction.Type,
		currency:         transaction.Currency,
		payee:            transaction.Payee,
		transferCurrency: transaction.TransferCurrency,
		transferAmount:   transaction.TransferAmount,
		splitParent:      transaction.splitParent,
		account:          transaction.Account,
		date:             transaction.Time.Format("2006-01-02"),
		amount:           transaction.Amount,
		sourceAmount:     transaction.SourceAmount,
		category:         transaction.Category,
		subCategory:      transaction.SubCategory,
		memo:             transaction.Memo,
		transferTo:       transaction.TransferAccount,
	}
}

// ValidateTransactions checks the extracted data for the problems that can be
// seen from the data alone: duplicate transactions, transfer amounts that fell
// back to the source amount, and accounts without transactions. A finding's
// severity marks whether it is confirmed or an interpretation.
func ValidateTransactions(data *ExtractedData) ValidationReport {
	report := ValidationReport{Findings: make([]Finding, 0)}

	type amounts struct{ income, expense big.Int }
	totals := map[string]*amounts{}
	seen := make(map[transactionKey]int, len(data.Transactions))
	firstHandle := make(map[transactionKey]int64)
	multipleSourceIdentities := make(map[transactionKey]bool)
	handles := make(map[int64]int)

	for _, transaction := range data.Transactions {
		key := keyOf(transaction)
		if seen[key] == 0 {
			firstHandle[key] = transaction.SourceHandle
		} else if transaction.SourceHandle == 0 || firstHandle[key] != transaction.SourceHandle {
			multipleSourceIdentities[key] = true
		}
		seen[key]++
		if transaction.SourceHandle != 0 {
			handles[transaction.SourceHandle]++
		}
	}

	for _, transaction := range data.Transactions {
		report.Summary.TransactionCount++
		report.Summary.Earliest, report.Summary.Latest = extendDateRange(report.Summary.Earliest, report.Summary.Latest, transaction.Time)

		switch transaction.Type {
		case ExtractedTypeIncome:
			report.Summary.IncomeCount++
			if totals[transaction.Currency] == nil {
				totals[transaction.Currency] = &amounts{}
			}
			totals[transaction.Currency].income.Add(&totals[transaction.Currency].income, big.NewInt(transaction.Amount))
		case ExtractedTypeExpense:
			report.Summary.ExpenseCount++
			if totals[transaction.Currency] == nil {
				totals[transaction.Currency] = &amounts{}
			}
			totals[transaction.Currency].expense.Add(&totals[transaction.Currency].expense, big.NewInt(transaction.Amount))
		case ExtractedTypeTransfer:
			report.Summary.TransferCount++
		}

		if count := handles[transaction.SourceHandle]; count > 1 {
			report.Findings = append(report.Findings, Finding{
				Severity: SeverityConfirmed, Kind: FindingRepeatedSourceHandle,
				Account: transaction.Account, Time: transaction.Time, Amount: transaction.Amount,
				Message: fmt.Sprintf("%d recovered rows carry source handle %d. All retained; their economic identity is not established", count, transaction.SourceHandle),
			})
			delete(handles, transaction.SourceHandle)
		}
		key := keyOf(transaction)

		if count := seen[key]; count > 1 && multipleSourceIdentities[key] {
			report.Findings = append(report.Findings, Finding{
				Severity: SeverityUncertain,
				Kind:     FindingDuplicateTransaction,
				Account:  transaction.Account,
				Time:     transaction.Time,
				Amount:   transaction.Amount,
				Message:  fmt.Sprintf("%d recovered records share visible details; they may be separate legitimate transactions. All records retained", count),
			})

			// One finding per duplicate group, not one per copy.
			delete(seen, key)
		}

		if transaction.Type == ExtractedTypeTransfer && transaction.TransferAmount == 0 {
			report.Findings = append(report.Findings, Finding{
				Severity:        SeverityUncertain,
				Kind:            FindingTransferAmountFallback,
				Account:         transaction.Account,
				TransferAccount: transaction.TransferAccount,
				Time:            transaction.Time,
				Amount:          transaction.Amount,
				Message:         "the receiving side could not be matched; some compatibility exports may use the source amount",
			})
		}
	}

	known := make(map[string]string, len(data.Accounts))

	for _, account := range data.Accounts {
		known[account.Name] = account.Currency
	}

	for _, transaction := range data.Transactions {
		if transaction.Type != ExtractedTypeTransfer {
			continue
		}

		currency, exists := known[transaction.TransferAccount]

		if !exists {
			report.Findings = append(report.Findings, Finding{
				Severity:        SeverityConfirmed,
				Kind:            FindingOrphanTransferAccount,
				Account:         transaction.Account,
				TransferAccount: transaction.TransferAccount,
				Time:            transaction.Time,
				Amount:          transaction.Amount,
				Message:         fmt.Sprintf("the transfer points at account %q, which the file does not hold", transaction.TransferAccount),
			})
		}

		if exists && currency == transaction.Currency && transaction.TransferAmount != 0 && transaction.TransferAmount != transaction.Amount {
			report.Findings = append(report.Findings, Finding{
				Severity:        SeverityUncertain,
				Kind:            FindingTransferAmountMismatch,
				Account:         transaction.Account,
				TransferAccount: transaction.TransferAccount,
				Time:            transaction.Time,
				Amount:          transaction.Amount,
				Message:         "the two sides of a same-currency transfer carry different amounts",
			})
		}
	}

	active := make(map[string]bool, len(data.Transactions))

	for _, transaction := range data.Transactions {
		active[transaction.Account] = true

		if transaction.TransferAccount != "" {
			active[transaction.TransferAccount] = true
		}
	}

	for _, account := range data.Accounts {
		if !active[account.Name] {
			report.Findings = append(report.Findings, Finding{
				Severity: SeverityInfo,
				Kind:     FindingAccountWithoutTransactions,
				Account:  account.Name,
				Message:  "the account has no transactions",
			})
		}
	}

	for currency, total := range totals {
		report.Summary.CurrencyTotals = append(report.Summary.CurrencyTotals, CurrencyTotal{currency, total.income.String(), total.expense.String()})
	}
	sort.Slice(report.Summary.CurrencyTotals, func(i, j int) bool {
		return report.Summary.CurrencyTotals[i].Currency < report.Summary.CurrencyTotals[j].Currency
	})
	if len(totals) == 1 {
		for currency, total := range totals {
			if currency != "" && total.income.IsInt64() && total.expense.IsInt64() {
				report.Summary.IncomeTotal = total.income.Int64()
				report.Summary.ExpenseTotal = total.expense.Int64()
			} else if currency == "" && total.income.IsInt64() && total.expense.IsInt64() { /* compatibility for callers with unknown currency; never displayed as known */
				report.Summary.IncomeTotal = total.income.Int64()
				report.Summary.ExpenseTotal = total.expense.Int64()
				report.Summary.TotalsUnavailable = true
			} else {
				report.Summary.TotalsUnavailable = true
			}
		}
	} else if len(totals) > 1 {
		report.Summary.TotalsUnavailable = true
	}
	reportSplitFindings(data, &report)

	return report
}

// reportSplitFindings compares the split links the file stores with its rows:
// the fragments' sum against the parent's stored total, and split links that
// point at a row the file does not hold.
func reportSplitFindings(data *ExtractedData, report *ValidationReport) {
	// Compare source rows, not rounded, filtered export fragments.
	parents := make([]int64, 0, len(data.splitChecks))
	for parent := range data.splitChecks {
		parents = append(parents, parent)
	}
	sort.Slice(parents, func(i, j int) bool { return parents[i] < parents[j] })
	for _, parent := range parents {
		check := data.splitChecks[parent]
		account := splitAccountOf(data, parent)
		if check.incomplete {
			report.Findings = append(report.Findings, Finding{
				Severity: SeverityUncertain, Kind: FindingSplitIncomplete, Account: account,
				Message: "a split has missing, unreadable or nonunique source rows; its total cannot be verified",
			})
			continue
		}
		if check.sum.Cmp(big.NewInt(check.total)) == 0 {
			continue
		}
		report.Findings = append(report.Findings, Finding{
			Severity: SeverityConfirmed,
			Kind:     FindingSplitTotalMismatch,
			Account:  account,
			Message: fmt.Sprintf("the signed source split fragments add up to %s but the parent row stores %s",
				formatSourceExact(&check.sum), formatSourceExact(big.NewInt(check.total))),
		})
	}

	if data.splitInvalidLinks > 0 {
		report.Findings = append(report.Findings, Finding{
			Severity: SeverityConfirmed, Kind: FindingSplitInvalidLinks,
			Message: fmt.Sprintf("%d split link(s) have absent, self-referential or conflicting handles; no parent was guessed", data.splitInvalidLinks),
		})
	}
	if data.splitReferencesWithoutRows > 0 {
		report.Findings = append(report.Findings, Finding{
			Severity: SeverityConfirmed,
			Kind:     FindingSplitBrokenReference,
			Message:  fmt.Sprintf("%d split link(s) point at a transaction row the file does not hold", data.splitReferencesWithoutRows),
		})
	}
}

// splitAccountOf returns the account of the first fragment of the split whose
// parent has the given handle, or an empty string when no fragment is left.
func splitAccountOf(data *ExtractedData, parent int64) string {
	for _, transaction := range data.Transactions {
		if transaction.splitParent == parent {
			return transaction.Account
		}
	}

	return ""
}

// extendDateRange returns the range of the given dates widened to include the
// given time.
func extendDateRange(earliest, latest, when time.Time) (time.Time, time.Time) {
	if when.IsZero() {
		return earliest, latest
	}

	if earliest.IsZero() || when.Before(earliest) {
		earliest = when
	}

	if latest.IsZero() || when.After(latest) {
		latest = when
	}

	return earliest, latest
}

func formatSourceExact(n *big.Int) string {
	sign := ""
	if n.Sign() < 0 {
		sign = "-"
	}
	abs := new(big.Int).Abs(n)
	q, r := new(big.Int), new(big.Int)
	q.QuoRem(abs, big.NewInt(10000), r)
	return fmt.Sprintf("%s%s.%04d", sign, q.String(), r.Int64())
}
