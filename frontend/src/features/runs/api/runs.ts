import { requestJson } from "@/lib/api-client";
import type {
  CreateRunRequest,
  CreateRunResponse,
  ListRunsResponse,
  RunStatus
} from "../types"

export async function listRuns(
  limit = 20,
  skip = 0,
  signal?: AbortSignal): Promise<ListRunsResponse> {
  const query = new URLSearchParams({
    limit: String(limit),
    skip: String(skip),
  })

  return requestJson<ListRunsResponse>(`/api/v1/runs?${query}`, { signal })
}

export async function getRun(runID: number, signal?: AbortSignal): Promise<RunStatus> {
  return requestJson<RunStatus>(`/api/v1/runs/${runID}`, { signal })
}

export async function createRun(
  request: CreateRunRequest
): Promise<CreateRunResponse> {
  return requestJson<CreateRunResponse>("/api/v1/runs", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(request),
  })
}

export function subscribeToRunEvents(runID: number): EventSource {
  return new EventSource(`/api/v1/runs/${runID}/events`)
}
