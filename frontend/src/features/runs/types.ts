export type RunState = "queued" | "running" | "completed" | "failed"

export type RunStatus = {
  artifact_id: number
  run_id: number
  dataset_id: number
  status: RunState
  prediction_count: number
  threshold: number
  accuracy: number | null
  precision: number | null
  recall: number | null
  f1: number | null
}

export type ListRunsResponse = {
  runs: RunStatus[]
  total_runs: number
  limit: number
  skip: number
}

export type CreateRunRequest = {
  artifact_id: number
  dataset_id: number
  threshold?: number
}

export type CreateRunResponse = {
  run_id: number
}
