// SPDX-FileCopyrightText: 2020-2026 MaysWind (i@mayswind.net)
// SPDX-License-Identifier: MIT

export interface ApiResponse<T> {
    readonly success: boolean;
    readonly result: T;
}

export interface ErrorResponse {
    readonly success: boolean;
    readonly errorCode: number;
    readonly errorMessage: string;
    readonly path: string;
}

export function buildErrorResponse(errorCode: number, errorMessage: string): ErrorResponse {
    const errorResponse: ErrorResponse = {
        success: false,
        errorCode: errorCode,
        errorMessage: errorMessage,
        path: ''
    };

    return errorResponse;
}
