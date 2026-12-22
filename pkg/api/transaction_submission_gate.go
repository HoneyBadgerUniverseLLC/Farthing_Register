// SPDX-FileCopyrightText: 2020-2026 Honey Badger Universe LLC
// SPDX-License-Identifier: GPL-3.0-or-later

package api

import (
	"github.com/James-HoneyBadger/honey-ledger/pkg/duplicatechecker"
	"sync"
)

// The completed-submission cache alone cannot exclude two simultaneous
// requests before a receipt is written. This local in-flight reservation
// remains active across the whole database operation, independent of cache TTL.
type transactionSubmissionGate struct {
	mu     sync.Mutex
	active map[transactionSubmissionKey]struct{}
}
type transactionSubmissionKey struct {
	kind    duplicatechecker.DuplicateCheckerType
	user    int64
	session string
}

func (g *transactionSubmissionGate) begin(kind duplicatechecker.DuplicateCheckerType, user int64, session string) (func(), bool) {
	key := transactionSubmissionKey{kind, user, session}
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.active == nil {
		g.active = make(map[transactionSubmissionKey]struct{})
	}
	if _, exists := g.active[key]; exists {
		return nil, false
	}
	g.active[key] = struct{}{}
	var once sync.Once
	return func() { once.Do(func() { g.mu.Lock(); defer g.mu.Unlock(); delete(g.active, key) }) }, true
}
