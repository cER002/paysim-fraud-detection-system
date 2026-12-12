import { requestJson } from "@/lib/api-client";
import type { ListTransactionsResponse, TransactionFilter } from "../types";

export async function listTransactions(
    datasetId: number,
    filter: TransactionFilter,
    limit = 20,
    skip = 0,
    signal?: AbortSignal,
): Promise<ListTransactionsResponse> {
    const query = new URLSearchParams({
        limit: String(limit),
        skip: String(skip)
    })
    if (filter.typeName !== "all") query.set("type_name", filter.typeName)
    if (filter.isFraud !== "all") query.set("is_fraud", filter.isFraud)

    return await requestJson<ListTransactionsResponse>(
        `/api/v1/datasets/${datasetId}/transactions?${query}`,
        { signal }
    )

}