// SPDX-FileCopyrightText: 2020-2026 MaysWind (i@mayswind.net)
// SPDX-FileCopyrightText: 2026 Honey Badger Universe LLC (modifications)
// SPDX-License-Identifier: GPL-3.0-or-later

package converter

import (
	"time"

	"github.com/James-HoneyBadger/honey-ledger/pkg/core"
	"github.com/James-HoneyBadger/honey-ledger/pkg/models"
)

// TransactionDataExporter defines the structure of transaction data exporter
type TransactionDataExporter interface {
	// ToExportedContent returns the exported data
	ToExportedContent(ctx core.Context, uid int64, transactions []*models.Transaction, accountMap map[int64]*models.Account, categoryMap map[int64]*models.TransactionCategory, tagMap map[int64]*models.TransactionTag, allTagIndexes map[int64][]int64) ([]byte, error)
}

// TransactionDataImporter defines the structure of transaction data importer
type TransactionDataImporter interface {
	// ParseImportedData returns the imported data
	ParseImportedData(ctx core.Context, user *models.User, data []byte, defaultTimezone *time.Location, additionalOptions TransactionDataImporterOptions, accountMap map[string]*models.Account, expenseCategoryMap map[string]map[string]*models.TransactionCategory, incomeCategoryMap map[string]map[string]*models.TransactionCategory, transferCategoryMap map[string]map[string]*models.TransactionCategory, tagMap map[string]*models.TransactionTag) (models.ImportedTransactionSlice, []*models.Account, []*models.TransactionCategory, []*models.TransactionCategory, []*models.TransactionCategory, []*models.TransactionTag, error)
}

// TransactionDataImporterWithDiagnostics is optional for importers that can
// report safe decoder counts (parsed and skipped rows with reasons) to the
// import preview. Diagnostics never include financial values.
type TransactionDataImporterWithDiagnostics interface {
	TransactionDataImporter
	ParseImportedDataWithDiagnostics(ctx core.Context, user *models.User, data []byte, defaultTimezone *time.Location, additionalOptions TransactionDataImporterOptions, accountMap map[string]*models.Account, expenseCategoryMap map[string]map[string]*models.TransactionCategory, incomeCategoryMap map[string]map[string]*models.TransactionCategory, transferCategoryMap map[string]map[string]*models.TransactionCategory, tagMap map[string]*models.TransactionTag) (models.ImportedTransactionSlice, []*models.Account, []*models.TransactionCategory, []*models.TransactionCategory, []*models.TransactionCategory, []*models.TransactionTag, *models.ImportPreviewDiagnostics, error)
}

// TransactionDataConverter defines the structure of transaction data converter
type TransactionDataConverter interface {
	TransactionDataExporter
	TransactionDataImporter
}
