export type Dataset = {
  dataset_id: number
  dataset_name: string
  source_type: "builtin" | "upload"
  original_filename: string | null
  row_count: number
  created_at: string
}

export type ListDatasetResponse = {
  datasets: Dataset[]
}

export type SourceState =
  | { kind: "sample" }
  | { kind: "choose" }
  | { kind: "checking"; fileName: string }
  | { kind: "ready"; dataset: Dataset }
  | { kind: "invalid"; message: string }