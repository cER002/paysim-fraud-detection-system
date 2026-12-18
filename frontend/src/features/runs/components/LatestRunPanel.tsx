import type { RunStatus } from "../types"
import { Link } from "react-router"
import { RunStatusBadge } from "./RunStatusBadge"
import { formatMetric } from "@/lib/format"

type LatestRunPanelProps = {
  latestRun: RunStatus | null
  createdRunId: number | null
  modelName: string | null
  streamError: string | null
}

export function LatestRunPanel({ latestRun , modelName, createdRunId, streamError }: LatestRunPanelProps) {
  return (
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
                {modelName ?? "Model"}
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
                      : formatMetric(value as number | null)}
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
  )
}
