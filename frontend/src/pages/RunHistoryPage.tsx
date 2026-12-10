import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import { getModels, type ModelArtifact } from "@/features/models"
import { listRuns, type ListRunsResponse } from "@/features/runs"
import { useEffect, useState } from "react"
import { Link } from "react-router"

const PAGE_SIZE = 8

export default function RunHistoryPage() {
  const [runsResponse, setRunsResponse] = useState<ListRunsResponse | null>(null)
  const [models, setModels] = useState<ModelArtifact[]>([])
  const [skip, setSkip] = useState(0)
  const [isLoading, setIsLoading] = useState(true)
  const [error, setError] = useState<string | null>(null)

  const runs = runsResponse?.runs ?? []
  const totalRuns = runsResponse?.total_runs ?? 0
  const modelById = new Map(models.map((model) => [model.artifact_id, model]))
  const firstRun = totalRuns === 0 ? 0 : skip + 1
  const lastRun = skip + runs.length
  const canGoNext = skip + PAGE_SIZE < totalRuns

  useEffect(() => {
    const controller = new AbortController()

    async function loadPage() {
      setIsLoading(true)
      setError(null)

      try {
        const [response, loadedModels] = await Promise.all([
          listRuns(PAGE_SIZE, skip, controller.signal),
          getModels(controller.signal),
        ])

        setRunsResponse(response)
        setModels(loadedModels)
      } catch (error: unknown) {
        if (error instanceof DOMException && error.name === "AbortError") return

        setError(
          error instanceof Error ? error.message : "Could not load run history."
        )
      } finally {
        if (!controller.signal.aborted) {
          setIsLoading(false)
        }
      }
    }

    void loadPage()

    return () => controller.abort()
  }, [skip])

  return (
    <div className="space-y-7">
      <section aria-labelledby="page-title" className="space-y-2">
        <h1 id="page-title" className="text-[32px] leading-10 font-semibold">
          Run history
        </h1>
        <p className="text-sm leading-[22px] text-muted-foreground">
          Review batch evaluations and open a run to inspect its predictions.
        </p>
      </section>

      <section aria-labelledby="runs-title" className="space-y-6">
        <div className="flex flex-wrap items-baseline justify-between gap-2">
          <h2 id="runs-title" className="text-lg leading-[26px] font-semibold">
            Prediction runs
          </h2>
          <p className="text-xs leading-[18px] text-muted-foreground">
            — = not available
          </p>
        </div>

        {isLoading ? (
          <p className="text-sm text-muted-foreground" aria-live="polite">
            Loading run history...
          </p>
        ) : error ? (
          <p className="text-sm text-destructive" role="alert">
            Could not load run history: {error}
          </p>
        ) : runs.length === 0 ? (
          <p className="rounded-lg border border-border p-6 text-sm text-muted-foreground">
            No prediction runs yet. Start a run to see it here.
          </p>
        ) : (
          <>
            <div className="overflow-x-auto rounded-lg border border-border">
              <table className="w-full min-w-[1200px] border-collapse text-left text-sm">
                <thead className="bg-muted text-xs leading-[18px] text-muted-foreground">
                  <tr>
                    <th scope="col" className="px-4 py-4 font-medium">Run ID</th>
                    <th scope="col" className="px-4 py-4 font-medium">Model</th>
                    <th scope="col" className="px-4 py-4 font-medium">Status</th>
                    <th scope="col" className="px-4 py-4 font-medium">Threshold</th>
                    <th scope="col" className="px-4 py-4 font-medium">Count</th>
                    <th scope="col" className="px-4 py-4 font-medium">Accuracy</th>
                    <th scope="col" className="px-4 py-4 font-medium">Precision</th>
                    <th scope="col" className="px-4 py-4 font-medium">Recall</th>
                    <th scope="col" className="px-4 py-4 font-medium">F1</th>
                    <th scope="col" className="px-4 py-4 font-medium">Open</th>
                  </tr>
                </thead>
                <tbody>
                  {runs.map((run) => {
                    const model = modelById.get(run.artifact_id)

                    return (
                      <tr key={run.run_id} className="border-t border-border">
                        <td className="px-4 py-4">
                          <Link to={`/runs/${run.run_id}`}
                            className="font-medium text-primary hover:underline"
                          >
                            #{run.run_id}
                          </Link>
                        </td>
                        <td className="px-4 py-4">
                          {model
                            ? `${model.model_type} (${model.feature_set})`
                            : `Artifact #${run.artifact_id}`}
                        </td>
                        <td className="px-4 py-4">
                          <Badge
                            variant={run.status === "failed" ? "destructive" : "secondary"}
                          >
                            {run.status}
                          </Badge>
                        </td>
                        <td className="px-4 py-4 tabular-nums">
                          {run.threshold.toFixed(2)}
                        </td>
                        <td className="px-4 py-4 tabular-nums">
                          {run.prediction_count.toLocaleString()}
                        </td>
                        <td className="px-4 py-4 tabular-nums">{formatMetric(run.accuracy)}</td>
                        <td className="px-4 py-4 tabular-nums">{formatMetric(run.precision)}</td>
                        <td className="px-4 py-4 tabular-nums">{formatMetric(run.recall)}</td>
                        <td className="px-4 py-4 tabular-nums">{formatMetric(run.f1)}</td>
                        <td className="px-4 py-4 tabular-nums">
                          <Link
                            to={`/runs/${run.run_id}`}
                            className="text-primary hover:underline"
                          >
                            Open
                          </Link>
                        </td>
                      </tr>
                    )
                  })}
                </tbody>
              </table>
            </div>

            <div className="flex flex-wrap items-center justify-between gap-4">
              <p className="text-sm text-muted-foreground" aria-live="polite">
                Showing {firstRun} - {lastRun} · {PAGE_SIZE} runs per page
              </p>
              <div className="flex gap-4">
                <Button
                  variant="outline"
                  size="lg"
                  disabled={skip === 0}
                  onClick={() => setSkip(Math.max(0, skip - PAGE_SIZE))}
                >
                  ← Previous
                </Button>
                <Button
                  variant="outline"
                  size="lg"
                  disabled={!canGoNext}
                  onClick={() => setSkip(skip + PAGE_SIZE)}
                >
                  Next →
                </Button>
              </div>
            </div>
          </>
        )}
      </section>

      <aside className="space-y-2 rounded-lg bg-muted p-5">
        <h2 className="text-sm font-semibold">Every result belongs to a run</h2>
        <p className="text-sm leading-[22px] text-muted-foreground">
          Open a run to compare ground truth with model flags. Transaction results
          are not browsed across runs.
        </p>
      </aside>
    </div>
  )
}

function formatMetric(value: number | null): string {
  return value === null ? "—" : `${(value * 100).toFixed(2)}%`
}
