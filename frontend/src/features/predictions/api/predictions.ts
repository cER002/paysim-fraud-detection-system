import { requestJson } from "@/lib/api-client";
import type { ListRunPredictionsResponse } from "../types";

export async function listRunPredictions(
  runId: number,
  limit = 20,
  skip = 0,
  signal?: AbortSignal): Promise<ListRunPredictionsResponse> {
  const query = new URLSearchParams({
    limit: String(limit),
    skip: String(skip),
  })

  return requestJson<ListRunPredictionsResponse>(`/api/v1/runs/${runId}/predictions?${query}`, { signal })
}
