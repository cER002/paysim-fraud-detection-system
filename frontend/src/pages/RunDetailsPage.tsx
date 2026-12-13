import { Card, CardContent, CardHeader } from "@/components/ui/card"
import { getModels, type ModelArtifact } from "@/features/models"
import { RunPredictionsTable } from "@/features/predictions"
import { getRun, RunStatusBadge, subscribeToRunEvents, type RunStatus } from "@/features/runs"
import { formatMetric } from "@/lib/format"
import { useEffect, useState } from "react"
import { Link, useParams } from "react-router"

function parseRunID(value: string | undefined): number | null {
  if (value === undefined || !/^[1-9]\d*$/.test(value)) return null
  const id = Number(value)
  return Number.isSafeInteger(id) ? id : null
}

export default function RunDetailsPage() {
  const runID = parseRunID(useParams().runID)

  const [run, setRun] = useState<RunStatus | null>(null)
  const [models, setModels] = useState<ModelArtifact[]>([])
  const [isLoading, setIsLoading] = useState(true)
  const [error, setError] = useState<string | null>(null)
  const [streamError, setStreamError] = useState<string | null>(null)

  const isFinished = run?.status === "completed" || run?.status === "failed"
  const runToWatch = run && run.run_id === runID && !isFinished ? run.run_id : null

  useEffect(() => {
    if (runID === null) return

    const controller = new AbortController()

    async function loadRun(id: number) {
      setIsLoading(true)
      setError(null)

      try {
        const [loadedRun, loadedModels] = await Promise.all([
          getRun(id, controller.signal),
          getModels(controller.signal),
        ])

        setRun(loadedRun)
        setModels(loadedModels)
      } catch (error: unknown) {
        if (error instanceof DOMException && error.name === "AbortError") return

        setError(error instanceof Error ? error.message : "Could not load the run.")
      } finally {
        if (!controller.signal.aborted) {
          setIsLoading(false)
        }
      }
    }

    void loadRun(runID)

    return () => controller.abort()
  }, [runID])

  useEffect(() => {
    if (runToWatch === null) return

    const eventSource = subscribeToRunEvents(runToWatch)

    eventSource.addEventListener("run-status", (e) => {
      if (!(e instanceof MessageEvent)) return

      const status = JSON.parse(e.data) as RunStatus
      setRun(status)

      if (status.status === "completed" || status.status === "failed") {
        eventSource.close()
      }
    })

    eventSource.onopen = () => setStreamError(null)
    eventSource.onerror = () => setStreamError("Connection interrupted. Trying to reconnect...")

    return () => eventSource.close()
  }, [runToWatch])

  const model = run ? models.find((m) => m.artifact_id === run.artifact_id) : undefined

  const metrics = run
    ? [
      { label: "Accuracy", value: run.accuracy },
      { label: "Precision", value: run.precision },
      { label: "Recall", value: run.recall },
      { label: "F1", value: run.f1 },
    ]
    : []

  return (
    <div className="space-y-7">
      <Link
        to="/runs"
        className="inline-block text-sm font-medium text-primary hover:underline"
      >
        ← Back to run history
      </Link>

      {runID === null ? (
        <p className="text-sm text-destructive" role="alert">
          Invalid run ID. Open a run from the run history.
        </p>
      ) : isLoading ? (
        <p className="text-sm text-muted-foreground" aria-live="polite">
          Loading run #{runID}...
        </p>
      ) : error || !run ? (
        <p className="text-sm text-destructive" role="alert">
          Could not load run #{runID}: {error ?? "No data returned."}
        </p>
      ) : (
        <>
          <Card role="region" aria-labelledby="page-title">
            <CardHeader>
              <div className="flex flex-wrap items-center gap-3">
                <h1 id="page-title" className="text-[32px] leading-10 font-semibold">
                  Run #{run.run_id}
                </h1>
                <RunStatusBadge status={run.status} />
              </div>
            </CardHeader>

            <CardContent className="space-y-6">
              {<dl className="grid gap-4 text-sm sm:grid-cols-3">
                <div className="space-y-1">
                  <dt className="text-xs leading-[18px] text-muted-foreground">Model</dt>
                  <dd className="font-medium">
                    {model
                      ? `${model.model_type} (${model.feature_set})`
                      : `Artifact #${run.artifact_id}`}
                  </dd>
                </div>
                <div className="space-y-1">
                  <dt className="text-xs leading-[18px] text-muted-foreground">Threshold</dt>
                  <dd className="font-medium tabular-nums">{run.threshold.toFixed(2)}</dd>
                </div>
                <div className="space-y-1">
                  <dt className="text-xs leading-[18px] text-muted-foreground">Predictions</dt>
                  <dd className="font-medium tabular-nums">
                    {run.prediction_count.toLocaleString()}
                  </dd>
                </div>
              </dl>}

              {<div className="space-y-3">
                <div className="flex flex-wrap items-baseline justify-between gap-2">
                  <h2 className="text-lg leading-[26px] font-semibold">Batch metrics</h2>
                  <p className="text-xs leading-[18px] text-muted-foreground">
                    Computed on this run's dataset, not training metrics · — = not available
                  </p>
                </div>
                <dl className="grid grid-cols-2 gap-4 sm:grid-cols-4">
                  {metrics.map((metric) => (
                    <div key={metric.label} className="space-y-1 rounded-lg bg-muted p-4">
                      <dt className="text-xs leading-[18px] text-muted-foreground">
                        {metric.label}
                      </dt>
                      <dd className="text-2xl font-semibold tabular-nums">
                        {formatMetric(metric.value)}
                      </dd>
                    </div>
                  ))}
                </dl>
              </div>}
            </CardContent>
          </Card>

          {streamError && (
            <p className="text-sm text-destructive" role="status">{streamError}</p>
          )}

          <RunPredictionsTable key={`${run.run_id}-${isFinished}`} runID={run.run_id} />
        </>
      )}
    </div>
  )
}