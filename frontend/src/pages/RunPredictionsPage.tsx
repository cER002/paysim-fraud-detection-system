import { Button } from "@/components/ui/button"
import { Label } from "@/components/ui/label"
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select"
import { Slider } from "@/components/ui/slider"
import { getDatasets, TransactionSource, type SourceState } from "@/features/datasets"
import { getModels, type ModelArtifact } from "@/features/models"
import { createRun, RunStatusBadge, subscribeToRunEvents, type RunStatus } from "@/features/runs"
import { useEffect, useState } from "react"
import { Link } from "react-router"

export default function RunPredictionsPage() {
  const [models, setModels] = useState<ModelArtifact[]>([])
  const [isLoadingModels, setIsLoadingModels] = useState(true)
  const [modelsError, setModelsError] = useState<string | null>(null)
  const [selectedArtifactId, setSelectedArtifactId] = useState("")
  const [builtinDatasetId, setBuiltinDatasetId] = useState<number | null>(null)
  const [source, setSource] = useState<SourceState>({ kind: "sample" })
  const [threshold, setThreshold] = useState(0.5)
  const [isSubmitting, setIsSubmitting] = useState(false)
  const [runError, setRunError] = useState<string | null>(null)
  const [latestRun, setLatestRun] = useState<RunStatus | null>(null)
  const [createdRunId, setCreatedRunId] = useState<number | null>(null)
  const [streamError, setStreamError] = useState<string | null>(null)

  const thresholdIsValid = threshold >= 0 && threshold <= 1
  const selectedModel = models.find(
    (model) => String(model.artifact_id) === selectedArtifactId
  )

  const datasetId =
    source.kind === "sample"
      ? builtinDatasetId
      : source.kind === "ready"
        ? source.dataset.dataset_id
        : null

  const sourceDisabledReason =
    source.kind === "choose"
      ? "Choose a CSV to upload, or switch to sample data."
      : source.kind === "checking"
        ? "Checking CSV..."
        : source.kind === "invalid"
          ? "Fix the CSV or switch to sample data."
          : datasetId === null
            ? "Sample dataset is unavailable"
            : null

  const canSubmit =
    selectedArtifactId !== "" &&
    selectedModel !== undefined &&
    datasetId !== null &&
    thresholdIsValid &&
    !isLoadingModels &&
    !isSubmitting

  const submitDisabledReason = isLoadingModels
    ? "Loading available models..."
    : sourceDisabledReason
    ?? (!selectedModel
      ? "Choose a model to start a run."
      : !thresholdIsValid
        ? "Enter a threshold between 0 and 1."
        : null)

  async function handleStartRun() {
    if (!canSubmit || datasetId === null) return

    setIsSubmitting(true)
    setRunError(null)

    try {
      const { run_id } = await createRun({
        artifact_id: Number(selectedArtifactId),
        dataset_id: datasetId,
        threshold,
      })

      setCreatedRunId(run_id)
      setLatestRun(null)

    } catch (error: unknown) {
      const message =
        error instanceof Error ? error.message : "Unknown status error"

      setRunError(
        `The request failed (${message}). Check run history before reetrying in case server accepted it.`
      )
    } finally {
      setIsSubmitting(false)
    }
  }

  useEffect(() => {
    const controller = new AbortController()

    async function loadModels() {
      try {
        const [loadedModels, datasets] = await Promise.all([
          getModels(controller.signal),
          getDatasets(controller.signal),
        ])
        setModels(loadedModels)
        setBuiltinDatasetId(
          datasets.find((d) => d.source_type === "builtin")?.dataset_id ?? null
        )
      } catch (error: unknown) {
        if (error instanceof DOMException && error.name === "AbortError") {
          return
        }

        setModelsError(
          error instanceof Error ? error.message : "Could not load models or datasets."
        )
      } finally {
        if (!controller.signal.aborted) {
          setIsLoadingModels(false)
        }
      }
    }

    void loadModels()

    return () => controller.abort()
  }, [])

  useEffect(() => {
    if (createdRunId === null) return

    const eventSource = subscribeToRunEvents(createdRunId)

    eventSource.addEventListener("run-status", (e) => {
      if (!(e instanceof MessageEvent)) return

      const status = JSON.parse(e.data) as RunStatus
      setLatestRun(status)

      if (status.status === "completed" || status.status === "failed") {
        eventSource.close()
      }
    })

    eventSource.onopen = () => setStreamError(null)
    eventSource.onerror = () => setStreamError("Connection interrupted. Trying to reconnect...")

    return () => eventSource.close()
  }, [createdRunId])

  return (
    <div>
      <section aria-labelledby="page-title" className="space-y-2">
        <h1
          id="page-title"
          className="text-[32px] leading-10 font-semibold"
        >
          Run Predictions
        </h1>
        <p className="text-sm leading-[22px] text-muted-foreground">
          Evaluate a trained model on synthetic mobile-money transactions.
        </p>
      </section>

      <div className="mt-7 grid grid-cols-1 gap-6 lg:grid-cols-[448px_minmax(0,1fr)]">
        <section
          aria-labelledby="configure-title"
          className="rounded-lg border border-border bg-background p-6"
        >
          <h2
            id="configure-title" className="text-lg leading-[26px] font-semibold">
            Configure a run
          </h2>

          <div className="mt-6 space-y-2">
            <Label htmlFor="trained-model">Trained model</Label>

            {isLoadingModels ? (
              <p className="text-sm text-muted-foreground" aria-live="polite">
                Loading models...
              </p>
            ) : modelsError ? (
              <p className="text-sm text-destructive" role="alert">
                {modelsError}
              </p>
            ) : models.length === 0 ? (
              <p className="text-sm text-muted-foreground">
                No models are available.
              </p>
            ) : (
              <Select
                value={selectedArtifactId || null}
                onValueChange={(value) => setSelectedArtifactId(String((value ?? "")))}
              >
                <SelectTrigger
                  id="trained-model"
                  className="h-[52px] w-full rounded-md border-border bg-background"
                >
                  <SelectValue>
                    {selectedModel?.model_type ?? "Choose a model"}
                  </SelectValue>
                </SelectTrigger>

                <SelectContent>
                  {models.map((model) => (
                    <SelectItem
                      key={model.artifact_id}
                      value={String(model.artifact_id)}
                    >
                      {model.model_type} ({model.feature_set}) · #{model.artifact_id}
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
            )
            }
          </div>

          <div className="mt-6">
            <TransactionSource value={source} onChange={setSource} />
          </div>

          <div className="mt-6 space-y-2">
            <div className="flex items-center justify-between">
              <Label htmlFor="threshold">Decision threshold</Label>

              <input
                id="threshold"
                type="number"
                min={0}
                max={1}
                step={0.01}
                value={threshold}
                onChange={(e) => setThreshold(Number(e.currentTarget.value))}
                aria-invalid={!thresholdIsValid}
                aria-describedby="threshold-help"
                className="w-16 rounded-md border border-input bg-background px-2 py-2 text-right text-sm tabular-nums focus-visible:outline-none focus-visible:ring-ring"
              />
            </div>

            <Slider
              min={0}
              max={1}
              step={0.01}
              value={Math.min(1, Math.max(0, threshold))}
              onValueChange={(value) => {
                const next = Array.isArray(value) ? value[0] : value
                if (typeof next === "number") {
                  setThreshold(next)
                }
              }}
              aria-label="Decision threshold"
            />

            <div className="flex justify-between text-xs leading-[18px] text-muted-foreground">
              <span>0.00</span>
              <span>1.00</span>
            </div>

            <p id="threshold-help" className="text-xs leading-[18px] text-muted-foreground">
              A transaction is flagged when its fraud probability is equal to, or above the threshold. Lower values flag more transactions, but may cause more false positives.
            </p>

            {!thresholdIsValid && (
              <p className="text-xs text-destructive" role="alert">
                Enter a value between 0 and 1.
              </p>
            )}
          </div>

          <Button
            type="button"
            className="mt-6 min-h-11 w-full justify-start gap-2"
            disabled={!canSubmit}
            onClick={() => void handleStartRun()}
          >
            {isSubmitting ? "Starting prediction run..." : "Start prediction run"}
          </Button>

          {submitDisabledReason && (
            <p className="mt-3 text-xs leading-[18px] text-muted-foreground">
              {submitDisabledReason}
            </p>
          )}

          <p className="mt-4 text-xs leading-[18px] text-muted-foreground">
            Runs a batch using the selected model, transactions and threshold.
          </p>

          {runError && (
            <p className="mt-3 text-sm text-destructive" role="alert">
              {runError}
            </p>
          )}
        </section>

        <section
          aria-labelledby="latest-title"
          className="rounded-lg border border-border bg-background p-6"
        >
          <h2 id="latest-title" className="text-lg leading-[26px] font-semibold">
            Latest run
          </h2>

          {latestRun ? (
              <div className="mt-6 space-y-5">
                <div className="flex items-start justify-between gap-4">
                  <div>
                    <Link
                      to={`/runs/${latestRun.run_id}`}
                      className="font-semibold text-primary hover:underline">
                      Run #{latestRun.run_id}
                    </Link>
                    <p className="mt-2 text-sm text-muted-foreground">
                      {models.find(
                        (model) => model.artifact_id === latestRun.artifact_id
                      )?.model_type ?? "Model"}
                      {" · "}
                      Threshold {latestRun.threshold.toFixed(2)}
                      {" · "}
                      {latestRun.prediction_count.toLocaleString()}
                    </p>
                  </div>

                  <RunStatusBadge status={latestRun.status} />
                </div>

                {latestRun.status === "completed" ? (
                  <div className="grid grid-cols-2 gap-4 lg:grid-cols-4">
                    {[
                      ["Accuracy", latestRun.accuracy],
                      ["Precision", latestRun.precision],
                      ["Recall", latestRun.recall],
                      ["F1 score", latestRun.f1],
                    ].map(([label, value]) => (
                      <div key={label} className="space-y-1">
                        <p className="text-xs text-muted-foreground">{label}</p>
                        <p className="text-2xl font-semibold tabular-nums">
                          {value === null
                            ? "—"
                            : `${(Number(value) * 100).toFixed(2)}%`}
                        </p>
                      </div>
                    ))}
                  </div>
                ) : (
                  <p className="text-sm text-muted-foreground" aria-live="polite">
                    {latestRun.status === "queued"
                      ? "Run queued. Waiting to begin."
                      : latestRun.status === "running"
                        ? "Predictions are in progress."
                        : "Batch metrics are unavailable for this run."}
                  </p>
                )}
              </div>
          ) : createdRunId !== null ? (
            <p className="mt-6 text-sm text-muted-foreground" aria-live="polite">
              Run #{createdRunId} was accepted. Loading its current status...
            </p>
          ) : (
            <p className="mt-6 text-sm text-muted-foreground">
              Your latest prediction run will appear here.
            </p>
          )}

          {streamError && (
            <p className="mt-4 text-sm text-destructive" role="status">
              {streamError}
            </p>
          )}
        </section>
      </div>
    </div>
  )
}
