// SPDX-FileCopyrightText: 2020-2026 Honey Badger Universe LLC
// SPDX-License-Identifier: GPL-3.0-or-later
import type { SplitView, TransactionView } from './bindings'

export interface LedgerFilter {
  query: string
  account: string
  type: string
  currency: string
  from: string
  through: string
}
export const emptyLedgerFilter: LedgerFilter = { query: '', account: '', type: '', currency: '', from: '', through: '' }

// Filter decoded source rows; transfers are included once, even when the
// selected account is their receiving side. Currency refers to the source row.
export function filterLedger(rows: TransactionView[], f: LedgerFilter): TransactionView[] {
  const terms = f.query.trim().toLowerCase().split(/\s+/).filter(Boolean)
  return rows.filter(t => {
    if (f.account && t.account !== f.account && !(t.type === 'Transfer' && t.transferAccount === f.account)) return false
    if (f.type && t.type !== f.type) return false
    if (f.currency && t.currency !== f.currency) return false
    if (f.from && t.time < f.from || f.through && t.time > f.through) return false
    const hay = [t.account, t.payee, t.currency, t.memo, t.category, t.subCategory, t.transferAccount, t.type, t.time].join(' ').toLowerCase()
    return terms.every(term => hay.includes(term))
  })
}

export interface LedgerTotal {
  currency: string
  income: bigint
  expense: bigint
  valid: boolean
}

// Never combine different currencies or count transfers as cash flow.
// BigInt preserves exact minor units during aggregation; reject source values
// that have already exceeded the safe integer range of the desktop bridge.
export function summarizeLedger(rows: TransactionView[]): LedgerTotal[] {
  const totals = new Map<string, LedgerTotal>()
  for (const t of rows) {
    if (t.type !== 'Income' && t.type !== 'Expense') continue
    let total = totals.get(t.currency)
    if (!total) {
      total = { currency: t.currency, income: 0n, expense: 0n, valid: Boolean(t.currency) }
      totals.set(t.currency, total)
    }
    const amount = exactMinor(t.amount)
    if (amount === null) { total.valid = false; continue }
    if (t.type === 'Income') total.income += amount
    else total.expense += amount
  }
  return [...totals.values()].sort((a,b) => a.currency.localeCompare(b.currency))
}

export function formatMinor(value: bigint): string {
  const absolute = value < 0n ? -value : value
  return (value < 0n ? '-' : '') + (absolute / 100n).toString() + '.' + (absolute % 100n).toString().padStart(2, '0')
}

// Accept decimal integer strings from the bridge; numeric fixtures are only
// accepted if they are already safe integers.
export function exactMinor(value: string | number): bigint | null {
  if (typeof value === 'number') return Number.isSafeInteger(value) ? BigInt(value) : null
  return /^-?\d+$/.test(value) ? BigInt(value) : null
}

export function groupLedger(rows: TransactionView[], by: 'category' | 'payee') {
  const groups = new Map<string, {name:string; currency:string; count:number; income:bigint; expense:bigint; valid:boolean}>()
  for (const row of rows) {
    const name = by === 'payee' ? row.payee : [row.category,row.subCategory].filter(Boolean).join(' / ')
    if (!name) continue
    const key = JSON.stringify([name,row.currency])
    let group = groups.get(key)
    if (!group) { group={name,currency:row.currency,count:0,income:0n,expense:0n,valid:!!row.currency};groups.set(key,group) }
    group.count++
    if (row.type !== 'Income' && row.type !== 'Expense') continue
    const amount=exactMinor(row.amount)
    if (amount===null) {group.valid=false;continue}
    if (row.type==='Income') group.income+=amount
    else group.expense+=amount
  }
  return [...groups.values()].sort((a,b)=>a.name.localeCompare(b.name)||a.currency.localeCompare(b.currency))
}

export function groupSplits(fragments: SplitView[]) {
  const groups = new Map<string, { parentHandle: string; fragments: SplitView[] }>()
  fragments.forEach((fragment, index) => {
    // No grouping based on date, account, payee, or value. Unknown parents
    // remain separate, and distinct fragments are never removed.
    const known = !!fragment.parentHandle && fragment.parentHandle !== '0'
    const key = known ? 'parent:' + fragment.parentHandle : 'unknown:' + index
    let group = groups.get(key)
    if (!group) {
      group = { parentHandle: known ? fragment.parentHandle : '', fragments: [] }
      groups.set(key, group)
    }
    group.fragments.push(fragment)
  })
  return [...groups.values()]
}

export function formatSourceAmount(value: string): string {
  const exact = exactMinor(value)
  if (exact === null) return 'Unreadable source amount'
  const abs = exact < 0n ? -exact : exact
  return (exact < 0n ? '-' : '') + (abs / 10000n).toString() + '.' + (abs % 10000n).toString().padStart(4, '0')
}
