import { requestJson } from "@/lib/api-client";
import type { FlagFilter, ListRunPredictionsResponse } from "../types";

export async function listRunPredictions(
  runId: number,
  flagged: FlagFilter,
  limit = 20,
  skip = 0,
  signal?: AbortSignal): Promise<ListRunPredictionsResponse> {
  const query = new URLSearchParams({
    limit: String(limit),
    skip: String(skip),
  })

  if (flagged !== "all") query.set("is_flagged", flagged)

  return requestJson<ListRunPredictionsResponse>(`/api/v1/runs/${runId}/predictions?${query}`, { signal })
}
