// SPDX-FileCopyrightText: 2020-2026 Honey Badger Universe LLC
// SPDX-License-Identifier: GPL-3.0-or-later

import { describe, expect, test } from '@jest/globals';

import { TransactionType } from '@/core/transaction.ts';
import { ImportTransaction, type ImportTransactionResponse } from '@/models/imported_transaction.ts';

function responseWithDuplicate(source: string, confidence: string): ImportTransactionResponse {
    return {
        type: TransactionType.Expense,
        categoryId: '10',
        originalCategoryName: 'Food',
        time: 1704888000,
        utcOffset: 0,
        sourceAccountId: '20',
        originalSourceAccountName: 'Checking',
        originalSourceAccountCurrency: 'USD',
        sourceAmount: 1250,
        tagIds: [],
        originalTagNames: [],
        comment: 'Coffee Shop',
        duplicateReview: {
            matches: [
                {
                    source,
                    confidence,
                    reasons: ['Same account, type and signed amount', 'Same local date', 'Description matches'],
                    transactionId: source === 'existing' ? '99' : undefined,
                    batchIndex: source === 'batch' ? 3 : undefined
                }
            ],
            truncated: false
        }
    };
}

describe('ImportTransaction duplicate review', () => {
    test('keeps the duplicate review returned by the parse endpoint', () => {
        const transaction = ImportTransaction.of(responseWithDuplicate('existing', 'exact'), 0);

        expect(transaction.selected).toBe(false);
        expect(transaction.valid).toBe(true);
        expect(transaction.duplicateReview?.matches).toHaveLength(1);
        expect(transaction.duplicateReview?.matches[0]?.confidence).toBe('exact');
        expect(transaction.duplicateReview?.truncated).toBe(false);
    });

    test('keeps in-file duplicate references without changing the create request', () => {
        const transaction = ImportTransaction.of(responseWithDuplicate('batch', 'probable'), 7);
        const request = transaction.toCreateRequest();

        expect(transaction.duplicateReview?.matches[0]?.source).toBe('batch');
        expect(transaction.duplicateReview?.matches[0]?.batchIndex).toBe(3);
        expect(request.sourceAmount).toBe(1250);
        expect(request.comment).toBe('Coffee Shop');
        expect(request.sourceAccountId).toBe('20');
    });
});
