export type TransactionPrediction = {
  transaction_id: number
  is_fraud: boolean
  is_flagged: boolean
  confidence: number | null
}

export type ListRunPredictionsResponse = {
  run_id: number
  total_predictions: number
  predictions: TransactionPrediction[]
}

export type FlagFilter = "all" | "true" | "false"