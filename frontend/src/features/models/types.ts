export type ModelArtifact = {
  artifact_id: number
  model_type: string
  feature_set: string
  model_accuracy: number | null
  model_precision: number | null
  model_recall: number | null
  model_f1: number | null
  model_pr_auc: number | null
  trained_at: string
}

export type ListModelsResponse = {
  models: ModelArtifact[]
}
