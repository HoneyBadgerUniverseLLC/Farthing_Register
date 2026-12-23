// SPDX-FileCopyrightText: 2020-2026 Honey Badger Universe LLC
// SPDX-License-Identifier: GPL-3.0-or-later

package api

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/James-HoneyBadger/honey-ledger/pkg/core"
	"github.com/James-HoneyBadger/honey-ledger/pkg/datastore"
	"github.com/James-HoneyBadger/honey-ledger/pkg/duplicatechecker"
	"github.com/James-HoneyBadger/honey-ledger/pkg/errs"
	"github.com/James-HoneyBadger/honey-ledger/pkg/models"
	"github.com/James-HoneyBadger/honey-ledger/pkg/settings"
	"github.com/James-HoneyBadger/honey-ledger/pkg/uuid"
)

type importReviewAPIEnvironment struct {
	ctx        *core.WebContext
	uid        int64
	accountA   int64
	accountB   int64
	categoryA  int64
	categoryB  int64
	categoryT  int64
	sessionSeq int
}

func newImportReviewAPIEnvironment(t *testing.T) *importReviewAPIEnvironment {
	t.Helper()

	config := &settings.Config{
		WorkingPath:                          t.TempDir(),
		MaxImportFileSize:                    64 * 1024 * 1024,
		EnableDuplicateSubmissionsCheck:      true,
		DuplicateSubmissionsInterval:         300,
		DuplicateSubmissionsIntervalDuration: 300 * time.Second,
		DuplicateCheckerType:                 settings.InMemoryDuplicateCheckerType,
		DatabaseConfig: &settings.DatabaseConfig{
			DatabaseType:      settings.Sqlite3DbType,
			DatabasePath:      filepath.Join(t.TempDir(), "import-review.db"),
			MaxIdleConnection: 1,
			MaxOpenConnection: 1,
		},
		UuidGeneratorType: settings.InternalUuidGeneratorType,
		UuidServerId:      7,
	}

	previousConfig := settings.Container.GetCurrentConfig()
	settings.SetCurrentConfig(config)

	require.NoError(t, datastore.InitializeDataStore(config))
	require.NoError(t, uuid.InitializeUuidGenerator(config))
	require.NoError(t, duplicatechecker.InitializeDuplicateChecker(config))

	t.Cleanup(func() {
		_ = datastore.Container.Close()
		settings.SetCurrentConfig(previousConfig)
	})

	modelsToSync := []any{
		new(models.User),
		new(models.Account),
		new(models.Transaction),
		new(models.TransactionCategory),
		new(models.TransactionTag),
		new(models.TransactionTagIndex),
		new(models.TransactionPictureInfo),
	}
	require.NoError(t, datastore.Container.UserStore.SyncStructs(new(models.User)))
	require.NoError(t, datastore.Container.UserDataStore.SyncStructs(modelsToSync...))

	ctx := &core.WebContext{Context: mustGinTestContext()}
	uid := int64(424242)
	ctx.SetTokenClaims(&core.UserTokenClaims{Uid: uid})

	user := &models.User{
		Uid:                  uid,
		Username:             "import-review",
		Email:                "import-review@example.invalid",
		Nickname:             "Import Review",
		DefaultCurrency:      "USD",
		TransactionEditScope: models.TRANSACTION_EDIT_SCOPE_ALL,
		Deleted:              false,
	}
	_, err := datastore.Container.UserStore.Choose(0).NewSession(ctx).Insert(user)
	require.NoError(t, err)

	env := &importReviewAPIEnvironment{ctx: ctx, uid: uid, accountA: 1001, accountB: 1002, categoryA: 2001, categoryB: 2002, categoryT: 2003}

	accounts := []*models.Account{
		{AccountId: env.accountA, Uid: uid, Category: models.ACCOUNT_CATEGORY_CHECKING_ACCOUNT, Type: models.ACCOUNT_TYPE_SINGLE_ACCOUNT, Name: "Checking", Currency: "USD", Color: "000000", Icon: 1, DisplayOrder: 1},
		{AccountId: env.accountB, Uid: uid, Category: models.ACCOUNT_CATEGORY_SAVINGS_ACCOUNT, Type: models.ACCOUNT_TYPE_SINGLE_ACCOUNT, Name: "Savings", Currency: "USD", Color: "000000", Icon: 2, DisplayOrder: 2},
	}
	_, err = datastore.Container.UserDataStore.Choose(uid).NewSession(ctx).Insert(accounts)
	require.NoError(t, err)

	categories := []*models.TransactionCategory{
		{CategoryId: 2101, Uid: uid, Type: models.CATEGORY_TYPE_EXPENSE, Name: "Food", Color: "000000"},
		{CategoryId: env.categoryA, Uid: uid, Type: models.CATEGORY_TYPE_EXPENSE, ParentCategoryId: 2101, Name: "Lunch", Color: "000000"},
		{CategoryId: 2102, Uid: uid, Type: models.CATEGORY_TYPE_INCOME, Name: "Salary", Color: "000000"},
		{CategoryId: env.categoryB, Uid: uid, Type: models.CATEGORY_TYPE_INCOME, ParentCategoryId: 2102, Name: "Pay", Color: "000000"},
		{CategoryId: 2103, Uid: uid, Type: models.CATEGORY_TYPE_TRANSFER, Name: "Transfer", Color: "000000"},
		{CategoryId: env.categoryT, Uid: uid, Type: models.CATEGORY_TYPE_TRANSFER, ParentCategoryId: 2103, Name: "Internal", Color: "000000"},
	}
	_, err = datastore.Container.UserDataStore.Choose(uid).NewSession(ctx).Insert(categories)
	require.NoError(t, err)

	return env
}

func mustGinTestContext() *gin.Context {
	gin.SetMode(gin.TestMode)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	return c
}

func (e *importReviewAPIEnvironment) contextWithRequest(request *http.Request) *core.WebContext {
	ginCtx, _ := gin.CreateTestContext(httptest.NewRecorder())
	ginCtx.Request = request
	ctx := &core.WebContext{Context: ginCtx}
	ctx.SetTokenClaims(&core.UserTokenClaims{Uid: e.uid})
	return ctx
}

func (e *importReviewAPIEnvironment) parseCSV(t *testing.T, content string) (*models.ImportTransactionResponsePageWrapper, error) {
	t.Helper()

	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	require.NoError(t, writer.WriteField("fileType", "honey_ledger_csv"))
	filePart, err := writer.CreateFormFile("file", "transactions.csv")
	require.NoError(t, err)
	_, err = filePart.Write([]byte(content))
	require.NoError(t, err)
	require.NoError(t, writer.Close())

	request := httptest.NewRequest(http.MethodPost, "/api/v1/transactions/parse_import.json", &body)
	request.Header.Set("Content-Type", writer.FormDataContentType())
	request.Header.Set(core.ClientTimezoneOffsetHeaderName, "0")

	result, apiErr := Transactions.TransactionParseImportFileHandler(e.contextWithRequest(request))

	if apiErr != nil {
		return nil, apiErr
	}

	wrapper, ok := result.(*models.ImportTransactionResponsePageWrapper)
	require.True(t, ok)

	return wrapper, nil
}

func (e *importReviewAPIEnvironment) importSelection(t *testing.T, responses []*models.ImportTransactionResponse, sessionId string) (int, *errs.Error) {
	t.Helper()

	requests := make([]*models.TransactionCreateRequest, 0, len(responses))

	for _, response := range responses {
		request := &models.TransactionCreateRequest{
			Type:                 response.Type,
			CategoryId:           response.CategoryId,
			Time:                 response.Time,
			UtcOffset:            response.UtcOffset,
			SourceAccountId:      response.SourceAccountId,
			DestinationAccountId: response.DestinationAccountId,
			SourceAmount:         response.SourceAmount,
			DestinationAmount:    response.DestinationAmount,
			TagIds:               response.TagIds,
			Comment:              response.Comment,
		}
		requests = append(requests, request)
	}

	payload, err := json.Marshal(&models.TransactionImportRequest{Transactions: requests, ClientSessionId: sessionId})
	require.NoError(t, err)

	request := httptest.NewRequest(http.MethodPost, "/api/v1/transactions/import.json", bytes.NewReader(payload))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set(core.ClientTimezoneOffsetHeaderName, "0")

	result, apiErr := Transactions.TransactionImportHandler(e.contextWithRequest(request))

	if apiErr != nil {
		return 0, apiErr
	}

	count, ok := result.(int)
	require.True(t, ok)

	return count, nil
}

const importReviewCSVHeader = "Time,Timezone,Type,Category,Sub Category,Account,Account Currency,Amount,Account2,Account2 Currency,Account2 Amount,Geographic Location,Tags,Description\n"

func importReviewCSV() string {
	return importReviewCSVHeader +
		"2024-03-01 10:00:00,+00:00,Expense,Food,Lunch,Checking,USD,12.50,,,,,,Lunch Cafe\n" +
		"2024-03-01 10:00:00,+00:00,Expense,Food,Lunch,Checking,USD,12.50,,,,,,Lunch Cafe\n" +
		"2024-03-02 09:00:00,+00:00,Expense,Food,Lunch,Checking,USD,12.50,,,,,,Lunch Cafe\n" +
		"2024-03-01 10:00:00,+00:00,Income,Salary,Pay,Checking,USD,100.00,,,,,,Employer\n" +
		"2024-03-01 12:00:00,+00:00,Transfer,Transfer,Internal,Checking,USD,50.00,Savings,USD,50.00,,,Move\n"
}

func TestImportPreviewDuplicateReviewAndSelectionSave(t *testing.T) {
	env := newImportReviewAPIEnvironment(t)

	preview, err := env.parseCSV(t, importReviewCSV())
	require.NoError(t, err)
	require.Len(t, preview.Items, 5)
	require.NotNil(t, preview.DuplicateSummary)

	assert.Equal(t, int32(5), preview.DuplicateSummary.Checked)
	assert.Equal(t, int32(3), preview.DuplicateSummary.RowsWithMatches)
	assert.Equal(t, int32(0), preview.DuplicateSummary.RowsWithExistingMatch)
	assert.Equal(t, int32(3), preview.DuplicateSummary.RowsWithBatchMatch)

	sameDayLunch := make([]*models.ImportTransactionResponse, 0, 2)
	nextDayLunch := (*models.ImportTransactionResponse)(nil)
	employer := (*models.ImportTransactionResponse)(nil)
	transfer := (*models.ImportTransactionResponse)(nil)

	for _, item := range preview.Items {
		switch {
		case item.Comment == "Lunch Cafe" && item.Time == time.Date(2024, 3, 1, 10, 0, 0, 0, time.UTC).Unix():
			sameDayLunch = append(sameDayLunch, item)
		case item.Comment == "Lunch Cafe":
			nextDayLunch = item
		case item.Comment == "Employer":
			employer = item
		case item.Comment == "Move":
			transfer = item
		}
	}

	require.Len(t, sameDayLunch, 2)
	require.NotNil(t, nextDayLunch)
	require.NotNil(t, employer)
	require.NotNil(t, transfer)

	// The two same-day identical rows are flagged as exact in-file duplicates,
	// but neither is removed or changed automatically.
	for _, item := range sameDayLunch {
		require.NotNil(t, item.DuplicateReview)
		require.NotEmpty(t, item.DuplicateReview.Matches)
		hasExact := false

		for _, match := range item.DuplicateReview.Matches {
			if match.Source == models.ImportDuplicateSourceBatch && match.Confidence == models.ImportDuplicateConfidenceExact {
				hasExact = true
			}
		}

		assert.True(t, hasExact)
	}

	require.NotNil(t, nextDayLunch.DuplicateReview)
	require.NotEmpty(t, nextDayLunch.DuplicateReview.Matches)
	for _, match := range nextDayLunch.DuplicateReview.Matches {
		assert.Equal(t, models.ImportDuplicateConfidenceProbable, match.Confidence)
		assert.Contains(t, match.Reasons, "Local dates differ by one day")
	}

	assert.Empty(t, employer.DuplicateReview.Matches)
	assert.Empty(t, transfer.DuplicateReview.Matches)

	// Save an explicit selection: keep one copy of the repeated row, skip the
	// in-file duplicates, and keep the income and transfer rows.
	selection := []*models.ImportTransactionResponse{sameDayLunch[0], employer, transfer}
	count, apiErr := env.importSelection(t, selection, "import-review-session-1")
	require.Nil(t, apiErr)
	assert.Equal(t, 3, count)

	allTransactions := make([]*models.Transaction, 0)
	require.NoError(t, datastore.Container.UserDataStore.Choose(env.uid).NewSession(env.ctx).Where("uid=? AND deleted=?", env.uid, false).Find(&allTransactions))
	require.Len(t, allTransactions, 4, "the transfer adds its outgoing and receiving rows")

	accounts := make([]*models.Account, 0)
	require.NoError(t, datastore.Container.UserDataStore.Choose(env.uid).NewSession(env.ctx).Where("uid=? AND deleted=?", env.uid, false).Find(&accounts))
	balances := map[int64]int64{}
	for _, account := range accounts {
		balances[account.AccountId] = account.Balance
	}
	assert.Equal(t, int64(3750), balances[env.accountA], "one expense, one income and one transfer")
	assert.Equal(t, int64(5000), balances[env.accountB])

	// Replaying the same import session is idempotent through the existing
	// submission guard and does not add rows.
	replayedCount, apiErr := env.importSelection(t, selection, "import-review-session-1")
	require.Nil(t, apiErr)
	assert.Equal(t, 3, replayedCount)

	allTransactions = allTransactions[:0]
	require.NoError(t, datastore.Container.UserDataStore.Choose(env.uid).NewSession(env.ctx).Where("uid=? AND deleted=?", env.uid, false).Find(&allTransactions))
	assert.Len(t, allTransactions, 4)

	// A re-import of the overlapping file now flags every row against the
	// existing ledger, without mutating any of it.
	previewAgain, err := env.parseCSV(t, importReviewCSV())
	require.NoError(t, err)
	require.NotNil(t, previewAgain.DuplicateSummary)
	assert.Equal(t, int32(5), previewAgain.DuplicateSummary.RowsWithExistingMatch)
	assert.Equal(t, int32(5), previewAgain.DuplicateSummary.RowsWithMatches)

	for _, item := range previewAgain.Items {
		require.NotNil(t, item.DuplicateReview)
		assert.NotEmpty(t, item.DuplicateReview.Matches)
	}

	allTransactions = allTransactions[:0]
	require.NoError(t, datastore.Container.UserDataStore.Choose(env.uid).NewSession(env.ctx).Where("uid=? AND deleted=?", env.uid, false).Find(&allTransactions))
	assert.Len(t, allTransactions, 4, "previewing duplicates must not change the ledger")
}

func TestImportPreviewMalformedFileLeavesLedgerUntouched(t *testing.T) {
	env := newImportReviewAPIEnvironment(t)

	malformed := importReviewCSVHeader +
		"not-a-date,+00:00,Expense,Food,Lunch,Checking,USD,12.50,,,,,,Broken\n"

	_, apiErr := env.parseCSV(t, malformed)
	require.NotNil(t, apiErr)

	count, err := datastore.Container.UserDataStore.Choose(env.uid).NewSession(env.ctx).Where("uid=? AND deleted=?", env.uid, false).Count(new(models.Transaction))
	require.NoError(t, err)
	assert.Zero(t, count)
}
