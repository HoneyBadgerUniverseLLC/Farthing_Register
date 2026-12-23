// SPDX-FileCopyrightText: 2020-2026 MaysWind (i@mayswind.net)
// SPDX-FileCopyrightText: 2026 Honey Badger Universe LLC (modifications)
// SPDX-License-Identifier: GPL-3.0-or-later

import { TransactionType } from '@/core/transaction.ts';

import type { TransactionCreateRequest, TransactionGeoLocationResponse } from './transaction.ts';

export class ImportTransaction implements ImportTransactionResponse {
    public type: number;
    public categoryId: string;
    public originalCategoryName: string;
    public time: number;
    public utcOffset: number;
    public sourceAccountId: string;
    public originalSourceAccountName: string;
    public originalSourceAccountCurrency: string;
    public destinationAccountId: string;
    public originalDestinationAccountName?: string;
    public originalDestinationAccountCurrency?: string;
    public sourceAmount: number;
    public destinationAmount: number;
    public tagIds: string[];
    public originalTagNames: string[];
    public comment: string;
    public geoLocation?: TransactionGeoLocationResponse;
    public duplicateReview?: ImportDuplicateReview;

    public actualCategoryName: string;
    public actualSourceAccountName: string;
    public actualDestinationAccountName?: string;
    public index: number;
    public selected: boolean;
    public valid: boolean;

    private constructor(response: ImportTransactionResponse, index: number) {
        this.type = response.type;
        this.categoryId = response.categoryId;
        this.originalCategoryName = response.originalCategoryName;
        this.time = response.time;
        this.utcOffset = response.utcOffset;
        this.sourceAccountId = response.sourceAccountId;
        this.originalSourceAccountName = response.originalSourceAccountName;
        this.originalSourceAccountCurrency = response.originalSourceAccountCurrency;
        this.destinationAccountId = response.destinationAccountId || '';
        this.originalDestinationAccountName = response.originalDestinationAccountName;
        this.originalDestinationAccountCurrency = response.originalDestinationAccountCurrency;
        this.sourceAmount = response.sourceAmount;
        this.destinationAmount = response.destinationAmount || 0;
        this.tagIds = response.tagIds || [];
        this.originalTagNames = response.originalTagNames || [];
        this.comment = response.comment;
        this.geoLocation = response.geoLocation;
        this.duplicateReview = response.duplicateReview;

        this.actualCategoryName = response.originalCategoryName;
        this.actualSourceAccountName = response.originalSourceAccountName;
        this.actualDestinationAccountName = response.originalDestinationAccountName;
        this.index = index;
        this.selected = false;
        this.valid = this.isTransactionValid();
    }

    public toCreateRequest(): TransactionCreateRequest {
        return {
            type: this.type,
            categoryId: this.categoryId,
            time: this.time,
            utcOffset: this.utcOffset,
            sourceAccountId: this.sourceAccountId,
            destinationAccountId: this.type === TransactionType.Transfer ? this.destinationAccountId : '0',
            sourceAmount: this.sourceAmount,
            destinationAmount: this.type === TransactionType.Transfer ? this.destinationAmount : 0,
            hideAmount: false,
            tagIds: this.tagIds,
            pictureIds: [],
            comment: ImportTransaction.truncateComment(this.comment),
            geoLocation: this.geoLocation,
            clientSessionId: ''
        };
    }

    // A transaction comment is limited to 255 characters. Imported files can
    // carry a longer note, and the server rejects the whole batch when one item
    // exceeds the limit, so the note is cut here (counting characters, not
    // UTF-16 code units) instead of losing the entire import.
    private static truncateComment(comment: string): string {
        if (!comment || comment.length <= 255) {
            return comment || '';
        }

        const characters = Array.from(comment);

        if (characters.length <= 255) {
            return comment;
        }

        return characters.slice(0, 255).join('');
    }

    public isTransactionValid(): boolean {
        if (this.type !== TransactionType.ModifyBalance && (!this.categoryId || this.categoryId === '0')) {
            return false;
        }

        if (!this.sourceAccountId || this.sourceAccountId === '0') {
            return false;
        }

        if (this.type === TransactionType.Transfer && (!this.destinationAccountId || this.destinationAccountId === '0')) {
            return false;
        }

        if (this.tagIds && this.tagIds.length) {
            for (const tagId of this.tagIds) {
                if (!tagId || tagId === '0') {
                    return false;
                }
            }
        }

        return true;
    }

    public static of(response: ImportTransactionResponse, index: number): ImportTransaction {
        return new ImportTransaction(response, index);
    }
}

export interface ImportTransactionRequest {
    readonly transactions: ImportTransactionRequestItem[];
}

export interface ImportTransactionRequestItem {
    readonly time: string;
    readonly utcOffset: string;
    readonly type: string;
    readonly categoryName?: string;
    readonly sourceAccountName?: string;
    readonly destinationAccountName?: string;
    readonly sourceAmount: string;
    readonly destinationAmount?: string;
    readonly geoLocation?: string;
    readonly tagNames?: string;
    readonly comment?: string;
}

export interface ImportDuplicateMatch {
    readonly source: string;
    readonly confidence: string;
    readonly reasons: string[];
    readonly transactionId?: string;
    readonly time?: number;
    readonly utcOffset?: number;
    readonly type?: number;
    readonly accountId?: string;
    readonly destinationAccountId?: string;
    readonly sourceAmount?: number;
    readonly destinationAmount?: number;
    readonly comment?: string;
    readonly batchIndex?: number;
}

export interface ImportDuplicateReview {
    readonly matches: ImportDuplicateMatch[];
    readonly truncated: boolean;
}

export interface ImportDuplicateSummary {
    readonly checked: number;
    readonly rowsWithMatches: number;
    readonly rowsWithExistingMatch: number;
    readonly rowsWithBatchMatch: number;
    readonly exactMatchCount: number;
    readonly probableMatchCount: number;
    readonly truncated: boolean;
    readonly existingScanTruncated: boolean;
    readonly unavailable?: boolean;
    readonly notice?: string;
}

export interface ImportSkippedBreakdown {
    readonly splitTotals: number;
    readonly investments: number;
    readonly noAmount: number;
    readonly noSourceHandle: number;
    readonly unreadableAmount: number;
    readonly noAccountOrDate: number;
    readonly transferReceivingSide: number;
    readonly transferWithoutAccount: number;
}

export interface ImportPreviewDiagnostics {
    readonly sourceFormat?: string;
    readonly parsedCount: number;
    readonly skippedCount: number;
    readonly skippedReasons?: string[];
    readonly skippedBreakdown?: ImportSkippedBreakdown;
    readonly decodingProblemCount?: number;
    readonly decodingProblemSummary?: string;
}

export interface ImportTransactionResponse {
    readonly type: number;
    readonly categoryId: string;
    readonly originalCategoryName: string;
    readonly time: number;
    readonly utcOffset: number;
    readonly sourceAccountId: string;
    readonly originalSourceAccountName: string;
    readonly originalSourceAccountCurrency: string;
    readonly destinationAccountId?: string;
    readonly originalDestinationAccountName?: string;
    readonly originalDestinationAccountCurrency?: string;
    readonly sourceAmount: number;
    readonly destinationAmount?: number;
    readonly tagIds: string[];
    readonly originalTagNames: string[];
    readonly comment: string;
    readonly geoLocation?: TransactionGeoLocationResponse;
    readonly duplicateReview?: ImportDuplicateReview;
}

export interface ImportTransactionResponsePageWrapper {
    readonly items: ImportTransactionResponse[];
    readonly totalCount: number;
    readonly duplicateSummary?: ImportDuplicateSummary;
    readonly diagnostics?: ImportPreviewDiagnostics;
}
