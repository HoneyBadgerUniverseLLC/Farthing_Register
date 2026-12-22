// SPDX-FileCopyrightText: 2020-2026 Honey Badger Universe LLC
// SPDX-License-Identifier: GPL-3.0-or-later

package api

import (
	"github.com/James-HoneyBadger/honey-ledger/pkg/duplicatechecker"
	"sync"
	"testing"
)

func TestTransactionSubmissionGateExcludesConcurrentReplay(t *testing.T) {
	var g transactionSubmissionGate
	release, ok := g.begin(duplicatechecker.DUPLICATE_CHECKER_TYPE_NEW_TRANSACTION, 7, "same-session")
	if !ok {
		t.Fatal("first submission rejected")
	}
	var wg sync.WaitGroup
	for i := 0; i < 100; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if done, ok := g.begin(duplicatechecker.DUPLICATE_CHECKER_TYPE_NEW_TRANSACTION, 7, "same-session"); ok {
				done()
				t.Error("concurrent duplicate accepted")
			}
		}()
	}
	wg.Wait()
	other, ok := g.begin(duplicatechecker.DUPLICATE_CHECKER_TYPE_NEW_TRANSACTION, 8, "same-session")
	if !ok {
		t.Fatal("different user blocked")
	}
	other()
	other, ok = g.begin(duplicatechecker.DUPLICATE_CHECKER_TYPE_IMPORT_TRANSACTIONS, 7, "same-session")
	if !ok {
		t.Fatal("different operation blocked")
	}
	other()
	release()
	next, ok := g.begin(duplicatechecker.DUPLICATE_CHECKER_TYPE_NEW_TRANSACTION, 7, "same-session")
	if !ok {
		t.Fatal("reservation not released")
	}
	release() // stale release must not remove next
	if done, ok := g.begin(duplicatechecker.DUPLICATE_CHECKER_TYPE_NEW_TRANSACTION, 7, "same-session"); ok {
		done()
		t.Fatal("stale release removed new reservation")
	}
	next()
}
