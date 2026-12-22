// SPDX-FileCopyrightText: 2020-2026 Honey Badger Universe LLC
// SPDX-License-Identifier: GPL-3.0-or-later
import { useCallback, useEffect, useMemo, useState } from 'react'
import { ClipboardSetText, EventsOn, OnFileDrop, OnFileDropOff } from '../wailsjs/runtime/runtime'
import {
  AnonymousDiagnostic,
  OpenFileDialog,
  OpenPath,
  Cancel,
  SaveFileDialog,
  Export,
 ExportFiltered,
 SetPrivateSession,
  RecentFiles,
  ClearRecentFiles,
} from '../wailsjs/go/main/App'
import type { ExtractionView, Progress } from './bindings'
import { useVirtual } from './virtual'
import { filterLedger, summarizeLedger, emptyLedgerFilter, formatMinor, exactMinor, groupLedger, groupSplits, formatSourceAmount } from './ledger'
import RawInspector from './Raw'
import { IncomeVersusExpense, CategoryBars, CumulativeLine, monthlySeries, spendingByCategory, spendingByPayee } from './charts'
import { accountHistory } from './history'

type Tab = 'overview' | 'accounts' | 'transactions' | 'categories' | 'payees' | 'transfers' | 'splits' | 'reports' | 'validation' | 'raw'

const FORMATS: { key: string; name: string }[] = [
  { key: 'csv', name: 'CSV' },
  { key: 'honeyledger', name: 'Honey Ledger CSV' },
  { key: 'tsv', name: 'TSV' },
  { key: 'xlsx', name: 'Excel workbook' },
  { key: 'json', name: 'JSON' },
  { key: 'qif', name: 'QIF' },
]

function amountOf(amount: string | number): string { const exact=exactMinor(amount); return exact===null ? "Unsafe amount" : formatMinor(exact) }

const count = (value: number) => value.toLocaleString()

function humanSize(size: number): string {
  if (size < 1024) return `${size} B`
  if (size < 1024 * 1024) return `${(size / 1024).toFixed(1)} KiB`
  return `${(size / 1024 / 1024).toFixed(1)} MiB`
}

export default function App() {
  const [view, setView] = useState<ExtractionView | null>(null)
  const [progress, setProgress] = useState<Progress | null>(null)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const [tab, setTab] = useState<Tab>('overview')
  const [theme, setTheme] = useState<'light' | 'dark'>(
    localStorage.getItem('hb-theme') === 'dark' ? 'dark' : 'light',
  )
  const [fontSize, setFontSize] = useState(() => { const n = Number(localStorage.getItem('hb-font-size')); return [16,18,20,22].includes(n) ? n : 18 })
  useEffect(() => { document.documentElement.style.fontSize = fontSize + 'px'; localStorage.setItem('hb-font-size', String(fontSize)) }, [fontSize])
  const [privateMode,setPrivateMode]=useState(false)
 const [recent, setRecent] = useState<string[]>([])
  const [exportKey, setExportKey] = useState('honeyledger')
  const [exportNote, setExportNote] = useState('')
  const [anonymousReport, setAnonymousReport] = useState<{hash:string; text:string} | null>(null)
  const [diagnosticNote, setDiagnosticNote] = useState('')
  const [query, setQuery] = useState('')
  const [ledgerFilter, setLedgerFilter] = useState(emptyLedgerFilter)
  const [sort, setSort] = useState<{ field: 'time' | 'amount' | 'account'; dir: 1 | -1 }>({ field: 'time', dir: 1 })

  const refreshRecent = useCallback(() => {
    RecentFiles()
      .then((list) => setRecent(list ?? []))
      .catch(() => setRecent([]))
  }, [])

  useEffect(() => {
    refreshRecent()
    const cancel = EventsOn('extract-progress', (data: unknown) => {
      setProgress(data as Progress)
    })
    return cancel
  }, [refreshRecent])

  useEffect(() => {
    document.documentElement.dataset.theme = theme
    localStorage.setItem("hb-theme", theme)
  }, [theme])

  const open = useCallback(
    async (path: string) => {
      if (!path || busy) return
      setBusy(true)
      setError('')
      setExportNote('')
      setProgress({ Phase: 'opening', Done: 0, Total: 0 })
      setView(null)
      setAnonymousReport(null)
      setDiagnosticNote('')
      try {
        const result = await OpenPath(path)
        setView(result as unknown as ExtractionView)
        setQuery('')
        setLedgerFilter(emptyLedgerFilter)
        setTab('overview')
        refreshRecent()
      } catch (err) {
        setError(String(err))
      } finally {
        setBusy(false)
        setProgress(null)
      }
    },
    [busy, refreshRecent],
  )

  const openDialog = useCallback(async () => {
    const path = await OpenFileDialog()
    if (path) await open(path)
  }, [open])

  useEffect(() => {
    OnFileDrop((_x, _y, paths) => {
      const path = paths.find((item) => /\.(mny|mbf)$/i.test(item))
      if (path) void open(path)
    }, false)
    return () => OnFileDropOff()
  }, [open])

  const exportTo = useCallback(async () => {
    if (!view) return
    setExportNote('')
    try {
      const path = await SaveFileDialog(exportKey)
      if (!path) return
      await Export(path, exportKey)
      setExportNote(`Wrote ${path}`)
    } catch (err) {
      setExportNote(`Export failed: ${err}`)
    }
  }, [view, exportKey])

  const clearRecent = useCallback(async () => {
    await ClearRecentFiles()
    refreshRecent()
  }, [refreshRecent])

  const workspaceOrder: Tab[] = ['overview', 'accounts', 'transactions', 'categories', 'payees', 'transfers', 'splits', 'reports', 'validation', 'raw']

  useEffect(() => {
    const onKey = (event: KeyboardEvent) => {
      const mod = event.ctrlKey || event.metaKey

      if (event.key === 'Escape' && busy) {
        Cancel()
        return
      }

      if (!mod || event.altKey) return

      const key = event.key.toLowerCase()

      if (key === 'o') {
        event.preventDefault()
        void openDialog()
      } else if (key === 'e') {
        event.preventDefault()
        void exportTo()
      } else if (key === 't') {
        event.preventDefault()
        setTheme((current) => (current === 'light' ? 'dark' : 'light'))
      } else if (key >= '1' && key <= '9') {
        event.preventDefault()
        setTab(workspaceOrder[Number(key) - 1])
      } else if (key === '0') {
        event.preventDefault()
        setTab('raw')
      }
    }

    window.addEventListener('keydown', onKey)

    return () => window.removeEventListener('keydown', onKey)
  }, [busy, openDialog, exportTo])

  const transactions = useMemo(() => {
    if (!view) return []
    const filtered = filterLedger(view.transactions, { ...ledgerFilter, query })
    const dir = sort.dir
    return [...filtered].sort((a, b) => {
      if (sort.field === 'time') return a.time.localeCompare(b.time) * dir
      if (sort.field === 'amount') return (BigInt(a.amount) < BigInt(b.amount) ? -1 : BigInt(a.amount) > BigInt(b.amount) ? 1 : 0) * dir
      return a.account.localeCompare(b.account) * dir
    })
  }, [view, query, sort, ledgerFilter])
  const ledgerTotals = useMemo(() => summarizeLedger(transactions), [transactions])

  const [reportAccount, setReportAccount] = useState('')

  const confirmed = view?.validation.filter((f) => f.severity === 'confirmed').length ?? 0
  const uncertain = view?.validation.filter((f) => f.severity === 'uncertain').length ?? 0

  const rowHeight=Math.max(34,Math.ceil(fontSize*2.25))
  const virtual = useVirtual(transactions.length, rowHeight, 8, tab === 'transactions', transactions)

  const [reportCurrency, setReportCurrency] = useState('')
  const currencies = useMemo(() => [...new Set((view?.transactions ?? []).map(t => t.currency))].sort(), [view])
  const selectedCurrency = currencies.includes(reportCurrency) ? reportCurrency : (currencies[0] ?? '')
  const mixedCurrencies = currencies.length > 1 || (view?.accounts.some(a => a.currency !== selectedCurrency) ?? false)
  const scoped = useMemo(() => (view?.transactions ?? []).filter(t => t.currency === selectedCurrency && t.currency !== ''), [view, selectedCurrency])
  const reportSafe = useMemo(() => { const t=summarizeLedger(scoped); return t.every(x=>x.valid && x.income>=0n && x.expense>=0n && x.income<=BigInt(Number.MAX_SAFE_INTEGER) && x.expense<=BigInt(Number.MAX_SAFE_INTEGER)) }, [scoped])
 const monthly = useMemo(() => reportSafe ? monthlySeries(scoped) : [], [scoped,reportSafe])
  const categories = useMemo(() => reportSafe ? spendingByCategory(scoped, 10) : [], [scoped,reportSafe])
  const payees = useMemo(() => reportSafe ? spendingByPayee(scoped, 10) : [], [scoped,reportSafe])
  const cumulative = useMemo(
    () => (view && !mixedCurrencies && selectedCurrency ? accountHistory(view.transactions, reportAccount) : { points: [], issue: '' }),
    [view, reportAccount, mixedCurrencies, selectedCurrency],
  )

  const splitGroups = useMemo(() => groupSplits(view?.splits ?? []), [view])
  const categoryGroups=useMemo(()=>groupLedger(view?.transactions??[], "category"),[view])
 const payeeGroups=useMemo(()=>groupLedger(view?.transactions??[], "payee"),[view])
 const allTotals=useMemo(()=>summarizeLedger(view?.transactions??[]),[view])
 const diagnosticsEmpty =
    view === null || (view.diagnostics.CorruptRows === 0 && view.diagnostics.UnresolvedRows === 0 && view.diagnostics.CorruptDefinitions === 0 && view.diagnostics.UnknownCatalogEntries === 0 && view.diagnostics.RowAliases === 0)

  return (
    <div className="app">
      <aside className="sidebar">
        <div className="brand">
          <span className="brand-mark" aria-hidden="true">☀</span>
          <div>
            <h1>HB SunRise</h1>
            <p>Microsoft Money file recovery</p>
          </div>
        </div>

        <nav aria-label="Workspaces">
          {workspaceOrder.map((key, index) => (
            <button
              key={key}
              className={tab === key ? 'nav active' : 'nav'}
              aria-current={tab === key ? 'page' : undefined}
              disabled={!view && key !== 'overview'}
              title={key === 'overview' ? 'Ctrl+1' : key === 'raw' ? 'Ctrl+0' : `Ctrl+${index + 1}`}
              onClick={() => setTab(key)}>
              {key[0].toUpperCase() + key.slice(1)}
              {key === 'validation' && !view && <span className="hint"> </span>}
            </button>
          ))}
        </nav>

        <section className="recent">
 <label><input type="checkbox" checked={privateMode} disabled={busy} onChange={async e=>{const v=e.target.checked; await SetPrivateSession(v);setPrivateMode(v);refreshRecent()}}/> Private session</label>
          <div className="recent-head">
            <h2>Recent files</h2>
            {recent.length > 0 && (
              <button className="link" onClick={clearRecent} title="Clear the recent files list">
                Clear
              </button>
            )}
          </div>
          {recent.length === 0 && <p className="muted">None yet.</p>}
          {recent.map((path) => (
            <button key={path} className="recent-item" title={path} onClick={() => void open(path)}>
              {path.split(/[\\/]/).pop()}
            </button>
          ))}
        </section>

        <div className="sidebar-foot">
          <details className="muted small"><summary>About and attribution</summary><p>Microsoft Money is a product of Microsoft Corporation. HB SunRise is independently developed and is not affiliated with, endorsed by, or sponsored by Microsoft Corporation. References identify compatible file formats only.</p><p>HB SunRise is distributed under GPL-3.0-or-later. See the supplied license and attribution notices.</p></details>
 <label>Text size <select aria-label="Text size" value={fontSize} onChange={e => setFontSize(Number(e.target.value))}>{[16,18,20,22].map(n => <option key={n} value={n}>{n}px</option>)}</select></label>
          <button className="link" title="Ctrl+T" onClick={() => setTheme(theme === 'light' ? 'dark' : 'light')}>
            {theme === 'light' ? 'Dark theme' : 'Light theme'}
          </button>
          <p className="muted small">
            Ctrl+O open · Ctrl+E export · Ctrl+T theme
            <br />
            Ctrl+1…9,0 workspaces · Esc cancel
          </p>
        </div>
      </aside>

      <main className="content">
        {!view && (
          <section className="hero">
            <div className="hero-card">
              <h1>Open a Microsoft Money file</h1>
              <p className="muted">
                Reads <code>.mny</code> data files and <code>.mbf</code> backups directly. The file is never modified, nothing leaves this
                computer.
              </p>
              <button className="primary" onClick={openDialog} disabled={busy}>
                Choose a file…
              </button>
              <p className="muted small">…or drop a file anywhere on this window.</p>
              {busy && (
                <div className="progress">
                  <div className="progress-track">
                    <div
                      className="progress-fill"
                      style={{ width: progress && progress.Total > 0 ? `${(progress.Done / progress.Total) * 100}%` : '8%' }}
                    />
                  </div>
                  <div className="progress-row">
                    <span className="muted">{progress ? `${progress.Phase}${progress.Total > 0 ? ` · ${progress.Done}/${progress.Total}` : ''}` : 'Working…'}</span>
                    <button className="link" onClick={() => void Cancel()}>
                      Cancel
                    </button>
                  </div>
                </div>
              )}
              {error && <div className="error">{error}</div>}
            </div>
          </section>
        )}

        {view && (
          <>
            <header className="filebar">
              <div>
                <h1>{view.file.name}</h1>
                <p className="muted">
                  {humanSize(view.file.size)} · extracted in {view.elapsed} · {count(view.skipped)} rows excluded
                </p>
              </div>
              <div className="filebar-actions">
                <select aria-label="Export format" value={exportKey} onChange={(e) => setExportKey(e.target.value)}>
                  {FORMATS.map((format) => (
                    <option key={format.key} value={format.key}>
                      {format.name}
                    </option>
                  ))}
                </select>
                <button className="primary" onClick={() => void exportTo()}>
                  Export
                </button>
                <button className="secondary" onClick={openDialog} disabled={busy}>
                  Open another…
                </button>
              </div>
            </header>

            {exportNote && <div className={exportNote.startsWith('Export failed') ? 'error' : 'note'}>{exportNote}</div>}
            {!diagnosticsEmpty && (
              <div className="warn">
                Decoder observations: {view.diagnostics.CorruptRows} rows undecodable, {view.diagnostics.UnresolvedRows} rows unresolved,
                {view.diagnostics.CorruptDefinitions > 0 ? ` ${view.diagnostics.CorruptDefinitions} definitions undecodable,` : ''}
                {view.diagnostics.UnknownCatalogEntries > 0 ? ` ${view.diagnostics.UnknownCatalogEntries} catalog entries unreadable,` : ''} {view.diagnostics.RowAliases > 0 ? ` ${view.diagnostics.RowAliases} repeated storage references suppressed,` : ''} see Raw for
                details.
              </div>
            )}

            {tab === 'overview' && (
              <section className="grid overview-grid" aria-label="Extraction overview">
                <div className="card wide overview-summary">
                  <h2>Extraction overview</h2>
                  <div className="metrics">
                    <div className="metric"><span>Accounts</span><strong>{count(view.accounts.length)}</strong></div>
                    <div className="metric"><span>Transactions</span><strong>{count(view.transactions.length)}</strong></div>
                    <div className="metric"><span>Rows left out</span><strong>{count(view.skipped)}</strong></div>
                  </div>
                </div>
                <div className="card">
                  <h2>Excluded rows</h2>
                  <p className="muted small">Source rows excluded from the transaction extraction.</p>
                  {view.skipped > 0 ? <ul className="reason-list">{view.skippedReasons.map((reason, index) => <li key={index}>{reason}</li>)}</ul> : <p>No rows excluded.</p>}
                </div>
                <div className="card">
                  <h2>Validation findings</h2>
                  <dl className="validation-counts">
                    <dt>Confirmed</dt><dd className="severity-confirmed">{count(confirmed)}</dd>
                    <dt>Uncertain</dt><dd className="severity-uncertain">{count(uncertain)}</dd>
                    <dt>Informational</dt><dd>{count(view.validation.length - confirmed - uncertain)}</dd>
                  </dl>
                  <button className="secondary report-link" onClick={() => setTab('validation')}>Open validation report →</button>
                </div>
                <div className="card wide file-details">
                  <h2>Source file</h2>
                  <dl>
                    <dt>Path</dt><dd>{view.file.path}</dd>
                    <dt>Size</dt><dd>{humanSize(view.file.size)}</dd>
                    <dt>SHA-256</dt><dd className="mono">{view.file.sha256}</dd>
                  </dl>
                </div>
              </section>
            )}

            {tab === 'accounts' && (
              <section className="table-wrap">
                <table>
                  <thead>
                    <tr>
                      <th>Account</th>
                      <th>Currency</th>
                      <th>State</th>
                    </tr>
                  </thead>
                  <tbody>
                    {view.accounts.map((account) => (
                      <tr key={account.name}>
                        <td><button className="link" onClick={() => { setQuery(''); setLedgerFilter({ ...emptyLedgerFilter, account: account.name }); setTab('transactions') }}>{account.name}</button></td>
                        <td className="mono">{account.currency}</td>
                        <td>
                          {account.closed && <span className="chip muted-chip" title="Marked closed in the file">closed</span>}
                          {account.hidden && <span className="chip muted-chip" title="Marked hidden in the file">hidden</span>}
                          {!account.closed && !account.hidden && <span className="muted">—</span>}
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </section>
            )}

            {tab === 'transactions' && (
              <section className="table-wrap">
                <div className="table-tools">
                  <input aria-label="Search transactions" placeholder="Search accounts, payees, currencies, memos…" value={query} onChange={(e) => setQuery(e.target.value)} />
                  <button className="secondary" onClick={() => { setQuery(''); setLedgerFilter(emptyLedgerFilter) }}>Reset filters</button>
                  <span className="muted">
                    {transactions.length} of {view.transactions.length} transactions
                  </span>
                </div>
                <div className="table-tools" style={{ flexWrap: 'wrap' }}>
                  <label>Account <select value={ledgerFilter.account} onChange={e => setLedgerFilter(f => ({ ...f, account: e.target.value }))}>
                    <option value="">All accounts</option>
                    {[...new Set(view.accounts.map(a => a.name))].sort().map(name => <option key={name}>{name}</option>)}
                  </select></label>
                  <label>Type <select value={ledgerFilter.type} onChange={e => setLedgerFilter(f => ({ ...f, type: e.target.value }))}>
                    <option value="">All types</option>
                    {[...new Set(view.transactions.map(t => t.type))].sort().map(type => <option key={type}>{type}</option>)}
                  </select></label>
                  <label>Source currency <select value={ledgerFilter.currency} onChange={e => setLedgerFilter(f => ({ ...f, currency: e.target.value }))}>
                    <option value="">All currencies</option>
                    {currencies.filter(Boolean).map(currency => <option key={currency}>{currency}</option>)}
                  </select></label>
                  <label>From <input type="date" value={ledgerFilter.from} onChange={e => setLedgerFilter(f => ({ ...f, from: e.target.value }))} /></label>
                  <label>Through <input type="date" value={ledgerFilter.through} onChange={e => setLedgerFilter(f => ({ ...f, through: e.target.value }))} /></label>
                </div>
                {ledgerFilter.from && ledgerFilter.through && ledgerFilter.from > ledgerFilter.through && <p className="warn">The start date is after the end date.</p>}
                <p className="muted small">Account filtering includes transfers into or out of the account. Amounts are source-row amounts, not account balances. The main Export button writes the entire extraction.</p>
 <button className="secondary filtered-export" disabled={!transactions.length || !["csv","tsv","json"].includes(exportKey)} onClick={async()=>{try{const path=await SaveFileDialog(exportKey);if(path){await ExportFiltered(path,exportKey,view.file.sha256,transactions.map(t=>t.index));setExportNote("Filtered export and manifest written.")}}catch(err){setExportNote("Export failed: "+err)}}}>Export filtered rows ({transactions.length})</button>
                <div className="card">
                  <h2>Filtered cash flow (excluding transfers)</h2>
                  {ledgerTotals.length === 0 && <p className="muted">No income or expense rows in this selection.</p>}
                  {ledgerTotals.map(total => <p key={total.currency} className="mono">{total.currency || 'Unknown currency'} · {total.valid ? `Income ${formatMinor(total.income)} · Expense ${formatMinor(total.expense)} · Net ${formatMinor(total.income - total.expense)}` : 'Totals unavailable: amount exceeds safe integer precision or currency is unknown'}</p>)}
                </div>
                <div className="virt-scroll" role="region" aria-label="Transaction list, scroll horizontally for all columns" tabIndex={0}>
                <div className="virt-grid">
                <div className="virt-head">
                  <button className="sortable sort-button" onClick={() => setSort({ field: 'time', dir: sort.field === 'time' ? ((sort.dir * -1) as 1 | -1) : 1 })}>
                    Date {sort.field === 'time' ? (sort.dir === 1 ? '↑' : '↓') : ''}
                  </button>
                  <span>Type</span>
                  <span>Account</span>
                  <button className="amount sortable sort-button" onClick={() => setSort({ field: 'amount', dir: sort.field === 'amount' ? ((sort.dir * -1) as 1 | -1) : 1 })}>
                    Amount {sort.field === 'amount' ? (sort.dir === 1 ? '↑' : '↓') : ''}
                  </button>
                  <span>Transfer</span>
                  <span>Category</span>
                  <span>Payee</span>
                  <span>Memo</span>
                </div>
                <div className="virt" ref={virtual.containerRef} onScroll={virtual.onScroll}>
                  <div style={{ height: virtual.totalHeight, position: 'relative' }}>
                    {transactions.slice(virtual.start, virtual.end).map((t, index) => (
                      <div className="virt-row" key={virtual.start + index} style={{ height:rowHeight, transform: `translateY(${virtual.offsetTop + index * rowHeight}px)` }}>
                        <span className="mono">{t.time}</span>
                        <span>
                          <span className={`chip ${t.type.toLowerCase()}`}>{t.type}</span>
                          {t.split && <span className="chip" title="Split transaction fragment">split</span>}
                        </span>
                        <span title={t.account}>{t.account}</span>
                        <span className="mono amount">{exactMinor(t.amount) !== null ? amountOf(t.amount) : 'Unsafe amount'} {t.currency || '?'}</span>
                        <span>
                          {t.transferAccount && (
                            <span className="muted">
                              {t.transferAccount}
                              {BigInt(t.transferAmount) > 0n && ` · ${amountOf(t.transferAmount)}`}
                            </span>
                          )}
                        </span>
                        <span>
                          {t.category && <span>{t.category}</span>}
                          {t.category && t.subCategory && <span className="muted"> / {t.subCategory}</span>}
                          {!t.category && t.subCategory && <span>{t.subCategory}</span>}
                        </span>
                        <span title={t.payee}>{t.payee}</span>
                        <span className="muted" title={t.memo}>{t.memo}</span>
                      </div>
                    ))}
                  </div>
                </div>
                </div>
                </div>
              </section>
            )}

            {tab === 'categories' && (
              <section className="table-wrap">
                <p className="muted">{categoryGroups.length} category/currency groups. Totals are never combined across currencies.</p>
                <table>
                  <thead>
                    <tr>
                      <th>Category</th>
                      <th className="amount">Count</th>
                      <th className="amount">Expense</th>
                      <th className="amount">Income</th>
                    </tr>
                  </thead>
                  <tbody>
                    {categoryGroups.map((category) => (
                      <tr key={JSON.stringify([category.name,category.currency])}>
                        <td>{category.name} · {category.currency || "Unknown"}</td>
                        <td className="mono amount">{category.count}</td>
                        <td className="mono amount">{category.valid ? formatMinor(category.expense) : '—'}</td>
                        <td className="mono amount">{category.valid ? formatMinor(category.income) : '—'}</td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </section>
            )}

            {tab === 'payees' && (
              <section className="table-wrap">
                <p className="muted">{payeeGroups.length} payee/currency groups. Totals are never combined across currencies.</p>
                <table>
                  <thead>
                    <tr>
                      <th>Payee</th>
                      <th className="amount">Count</th>
                      <th className="amount">Expense</th>
                      <th className="amount">Income</th>
                    </tr>
                  </thead>
                  <tbody>
                    {payeeGroups.map((payee) => (
                      <tr key={JSON.stringify([payee.name,payee.currency])}>
                        <td>{payee.name} · {payee.currency || "Unknown"}</td>
                        <td className="mono amount">{payee.count}</td>
                        <td className="mono amount">{payee.valid ? formatMinor(payee.expense) : '—'}</td>
                        <td className="mono amount">{payee.valid ? formatMinor(payee.income) : '—'}</td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </section>
            )}

            {tab === 'transfers' && (
              <section className="table-wrap">
                <p className="muted">
                  {view.transfers.length} transfers. A receiving amount is inferred from matching source rows. Ambiguous or missing matches remain unknown.
                </p>
                <table>
                  <thead>
                    <tr>
                      <th>Date</th>
                      <th>From</th>
                      <th>To</th>
                      <th className="amount">Amount</th>
                      <th className="amount">Received</th>
                      <th>Match</th>
                      <th>Memo</th>
                    </tr>
                  </thead>
                  <tbody>
                    {view.transfers.map((transfer, index) => (
                      <tr key={index}>
                        <td className="mono">{transfer.date}</td>
                        <td>{transfer.account}</td>
                        <td>{transfer.transferAccount}</td>
                        <td className="mono amount">{amountOf(transfer.amount)}</td>
                        <td className="mono amount">{transfer.matched ? amountOf(transfer.transferAmount) : '—'}</td>
                        <td>
                          <span className={`chip ${transfer.matched ? 'matched' : 'uncertain'}`}>
                            {transfer.matched ? 'inferred match' : 'unknown'}
                          </span>
                        </td>
                        <td className="muted">{transfer.memo}</td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </section>
            )}

            {tab === 'splits' && (
              <section className="table-wrap">
                <p className="muted">
                  {splitGroups.length} recovered split groups · {view.splits.length} fragments.
                  Expand a group to inspect every original fragment, grouped only by its source parent.
                  Source amounts retain their sign and all four decimal places.
                </p>
                {splitGroups.map((group, index) => (
                  <details className="card" key={group.parentHandle || 'unknown-' + index}>
                    <summary>
                      {group.parentHandle ? 'Split #' + group.parentHandle : 'Unknown split parent'} · {group.fragments.length} fragments · {[...new Set(group.fragments.map(f => f.account))].join(', ')} · {[...new Set(group.fragments.map(f => f.date))].join(', ')}
                    </summary>
                    <table>
                      <thead><tr><th>Source row</th><th>Date</th><th>Account</th><th>Category</th><th className="amount">Source amount</th><th>Memo</th></tr></thead>
                      <tbody>{group.fragments.map((fragment, fragmentIndex) => (
                        <tr key={fragmentIndex}>
                          <td className="mono">{fragment.sourceHandle === '0' ? 'Unknown' : fragment.sourceHandle}</td>
                          <td className="mono">{fragment.date}</td>
                          <td>{fragment.account}</td>
                          <td>{[fragment.category, fragment.subCategory].filter(Boolean).join(' / ')}</td>
                          <td className="mono amount">{formatSourceAmount(fragment.sourceAmount)} {fragment.currency || '?'}</td>
                          <td className="muted">{fragment.memo}</td>
                        </tr>
                      ))}</tbody>
                    </table>
                  </details>
                ))}
              </section>
            )}

            {tab === 'reports' && (
              <section className="grid">
                <div className="card wide">
                  <h2>Income versus expenses</h2>
                  <label>Report currency <select value={selectedCurrency} onChange={e => setReportCurrency(e.target.value)}>
                    {currencies.map(currency => <option key={currency} value={currency}>{currency || 'Unknown currency'}</option>)}
                  </select></label>
                  <p className="muted small">Reports use one source currency at a time; no exchange rates are inferred.</p>
                  {!reportSafe ? <p className="warn">Chart unavailable: amounts exceed safe display precision.</p> : monthly.length > 0 ? <IncomeVersusExpense months={monthly} /> : <p className="muted">No income or expense transactions to chart.</p>}
                </div>
                <div className="card">
                  <h2>Spending by category</h2>
                  {!reportSafe ? <p className="warn">Chart unavailable: amounts exceed safe display precision.</p> : categories.length > 0 ? <CategoryBars slices={categories} /> : <p className="muted">No expenses to chart.</p>}
                </div>
                <div className="card">
                  <h2>Spending by payee</h2>
                  {!reportSafe ? <p className="warn">Chart unavailable: amounts exceed safe display precision.</p> : payees.length > 0 ? <CategoryBars slices={payees} title="Spending by payee" /> : <p className="muted">No expenses with a payee to chart.</p>}
                </div>
                <div className="card">
                  <h2>Cumulative change from the transactions in the file</h2>
                  <select value={reportAccount} onChange={(e) => setReportAccount(e.target.value)}>
                    <option value="">All accounts</option>
                    {view.accounts.map((account) => (
                      <option key={account.name} value={account.name}>
                        {account.name}
                      </option>
                    ))}
                  </select>
                  {mixedCurrencies || !selectedCurrency ? <p className="warn">Cumulative history is unavailable for mixed or unknown currencies until currency-aware transfer reconciliation is supported.</p> : cumulative.issue ? <p className="warn">History unavailable: {cumulative.issue}</p> : <CumulativeLine points={cumulative.points} />}
                  <p className="muted small">
                    Calculated from the transactions this file holds; it is not a Money account balance, because opening balances are not decoded.
                  </p>
                </div>
              </section>
            )}

            {tab === 'validation' && (
              <section className="table-wrap">
                <div className="card">
                  <h2>Private diagnostic</h2>
                  <p className="muted">Optional counts only: no file path, hash, names, dates, amounts or source IDs. Nothing is uploaded. Review the report before sharing it.</p>
                  <button className="secondary" onClick={async () => {
                    setDiagnosticNote('')
                    try { setAnonymousReport({hash: view.file.sha256, text: await AnonymousDiagnostic(view.file.sha256)}) }
                    catch { setAnonymousReport(null); setDiagnosticNote('Unable to prepare the diagnostic. Reopen the file and try again.') }
                  }}>Prepare anonymous diagnostic</button>
                  {anonymousReport?.hash === view.file.sha256 && <>
                    <pre className="mono" style={{whiteSpace:'pre-wrap'}}>{anonymousReport.text}</pre>
                    <button className="secondary" onClick={async () => {
                      try { setDiagnosticNote(await ClipboardSetText(anonymousReport.text) ? 'Counts copied. Share only if you choose.' : 'Clipboard unavailable; select the report text to copy.') }
                      catch { setDiagnosticNote('Clipboard unavailable; select the report text to copy.') }
                    }}>Copy counts</button>
                    <button className="secondary" onClick={() => { setAnonymousReport(null); setDiagnosticNote('') }}>Clear diagnostic</button>
                  </>}
                  {diagnosticNote && <p role="status" className="muted">{diagnosticNote}</p>}
                </div>
                <div className="summary-strip">
                  <span>
                    <strong>{view.validationSummary.transactionCount}</strong> transactions
                  </span>
                  <span>
                    <strong>{view.validationSummary.incomeCount}</strong> income
                  </span>
                  <span>
                    <strong>{view.validationSummary.expenseCount}</strong> expenses
                  </span>
                  <span>
                    <strong>{view.validationSummary.transferCount}</strong> transfers
                  </span>
                  <span className="mono">
                    {allTotals.map(t=><span key={t.currency}>{t.currency || 'Unknown'}: {t.valid ? `in ${formatMinor(t.income)} · out ${formatMinor(t.expense)}` : 'unavailable'}; </span>)}
                  </span>
                  {view.validationSummary.earliest && (
                    <span className="mono">
                      {view.validationSummary.earliest} → {view.validationSummary.latest}
                    </span>
                  )}
                </div>
                <p className="muted small">
                  Counts and totals are calculated from the transactions this file holds; they are not Money account balances.
                </p>
                {view.validation.length === 0 && <p className="muted">Validation found nothing to report.</p>}
                {view.validation.map((finding, index) => (
                  <div className="finding" key={index}>
                    <span className={`chip ${finding.severity}`}>{finding.severity}</span>
                    <div>
                      <strong>{finding.kind}</strong>
                      <p>{finding.message}</p>
                      {(finding.account || finding.time) && (
                        <p className="muted">
                          {finding.account} {finding.time} {BigInt(finding.amount) !== 0n && `· ${amountOf(finding.amount)}`}
                        </p>
                      )}
                    </div>
                  </div>
                ))}
              </section>
            )}

            {tab === 'raw' && <RawInspector file={view.file} />}
          </>
        )}
      </main>
    </div>
  )
}
