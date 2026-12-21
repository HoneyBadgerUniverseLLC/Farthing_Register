// SPDX-FileCopyrightText: 2020-2026 Honey Badger Universe LLC
// SPDX-License-Identifier: GPL-3.0-or-later
package cmd

import (
	"github.com/James-HoneyBadger/honey-ledger/pkg/core"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestBackupRoutesRequireExclusiveAccess(t *testing.T) {
	router := gin.New()
	router.Use(func(c *gin.Context) {
		release, ok := core.TryLedgerAccess(requiresExclusiveLedgerAccess(c.Request.Method, c.FullPath()))
		if !ok {
			c.AbortWithStatus(http.StatusServiceUnavailable)
			return
		}
		defer release()
		c.Next()
	})
	for _, path := range []string{"/api/v1/backups/create.json", "/api/v1/backups/restore.json"} {
		router.POST(path, func(c *gin.Context) {
			_, ok := core.TryLedgerAccess(false)
			require.False(t, ok)
			c.Status(http.StatusOK)
		})
	}
	for _, path := range []string{"/api/v1/backups/create.json", "/api/v1/backups/restore.json"} {
		release, ok := core.TryLedgerAccess(false)
		require.True(t, ok)
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest(http.MethodPost, path, nil))
		release()
		require.Equal(t, http.StatusServiceUnavailable, w.Code)
		w = httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest(http.MethodPost, path, nil))
		require.Equal(t, http.StatusOK, w.Code)
	}
	require.False(t, requiresExclusiveLedgerAccess(http.MethodGet, "/api/v1/backups/list.json"))
}
