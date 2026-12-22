// SPDX-FileCopyrightText: 2020-2026 Honey Badger Universe LLC
// SPDX-License-Identifier: GPL-3.0-or-later
// Shapes of the data the Go backend returns. The runtime functions themselves
// live in the generated wailsjs modules next to this file.

export interface Progress {
  Phase: string
  Done: number
  Total: number
}

export interface FileInfo {
  path: string
  name: string
  size: number
  sha256: string
}

export interface AccountView {
  name: string
  currency: string
  closed: boolean
  hidden: boolean
}

export interface TransactionView {
 index: number
  time: string
  type: string
  account: string
  currency: string
  amount: string
  transferAccount: string
  transferAmount: string
  category: string
  subCategory: string
  memo: string
  payee: string
  split: boolean
}

export interface CategorySummaryView {
  path: string
  count: number
  expense: string
  income: string
}

export interface TransferView {
  date: string
  account: string
  transferAccount: string
  amount: string
  transferAmount: string
  matched: boolean
  memo: string
}

export interface SplitView {
  parentHandle: string
  sourceHandle: string
  sourceAmount: string
  currency: string
  date: string
  account: string
  category: string
  subCategory: string
  amount: string
  memo: string
}

export interface FindingView {
  severity: string
  kind: string
  account: string
  transferAccount: string
  time: string
  amount: string
  message: string
}

export interface DiagnosticsView {
  CorruptRows: number
  RowAliases: number
  UnresolvedRows: number
  CorruptDefinitions: number
  UnknownCatalogEntries: number
  Samples: string[]
}

export interface ExtractionView {
  file: FileInfo
  accounts: AccountView[]
  transactions: TransactionView[]
  categories: CategorySummaryView[]
  payees: PayeeSummaryView[]
  transfers: TransferView[]
  splits: SplitView[]
  skipped: number
  skippedReasons: string[]
  diagnostics: DiagnosticsView
  validation: FindingView[]
  validationSummary: ValidationSummaryView
  elapsed: string
}

export interface PayeeSummaryView {
  name: string
  count: number
  expense: string
  income: string
}

export interface ValidationSummaryView {
  transactionCount: number
  incomeCount: number
  expenseCount: number
  transferCount: number
  incomeTotal: string
  expenseTotal: string
  earliest: string
  latest: string
}
