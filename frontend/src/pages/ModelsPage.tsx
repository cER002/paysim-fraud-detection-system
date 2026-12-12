import { Button } from "@/components/ui/button"
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card"
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table"
import { getModels, type ModelArtifact } from "@/features/models"
import { formatDate, formatMetric } from "@/lib/format"
import { useEffect, useState } from "react"
import { Link } from "react-router"

const COLUMNS = ["Artifact / Model Type", "Feature set", "Trained", "Accuracy", "Precision", "Recall", "F1", "PR-AUC"]

export default function ModelsPage() {
  const [models, setModels] = useState<ModelArtifact[]>([])
  const [isLoading, setIsLoading] = useState(true)
  const [error, setError] = useState<string | null>(null)
  const [reloadCount, setReloadCount] = useState(0)

  useEffect(() => {
    const controller = new AbortController()

    async function loadModels() {
      setIsLoading(true)
      setError(null)

      try {
        setModels(await getModels(controller.signal))
      } catch (error: unknown) {
        if (error instanceof DOMException && error.name === "AbortError") return

        setError(error instanceof Error ? error.message : "Could not load models")
      } finally {
        if (!controller.signal.aborted) {
          setIsLoading(false)
        }
      }
    }

    void loadModels()

    return () => controller.abort()
  }, [reloadCount])

  return (
    <div className="space-y-7">
      <section aria-labelledby="page-title" className="space-y-2">
        <h1 id="page-title" className="text-[32px] leading-10 font-semibold">Models</h1>
        <p className="text-sm leading-[22px] text-muted-foreground">
          Browser trained artifacts and their training evalation metadata.
        </p>
      </section>

      <aside className="space-y-2 rounded-lg bg-muted p-5">
        <h2 className="text-sm font-semibold">Training evaluation, not performance</h2>
        <p className="text-sm leading-[22px] text-muted-foreground">
          Metrics below belong to each artifact's training evaluation. Run history reports separate batch metrics.
        </p>
      </aside>

      <section aria-label="Model artifacts" className="space-y-4">
        {isLoading ? (
          <p className="text-sm text-muted-foreground" aria-live="polite">Loading models...</p>
        ) : error ? (
          <div className="flex flex-wrap items-center gap-4" role="alert">
            <p className="text-sm text-destructive">Could not load models: {error}</p>
            <Button
              type="button"
              variant="outline"
              size="sm"
              onClick={() => setReloadCount((count) => count + 1)}
            >
              Try again
            </Button>
          </div>
        ) : models.length === 0 ? (
          <p className="rounded-lg border border-border p-6 text-sm text-muted-foreground">
            No trained artifacts found.
          </p>
        ) : (
          <>
            <div className="overflow-hidden rounded-lg border border-border">
              <Table className="min-2-[1080px]">
                <TableHeader className="bg-muted">
                  <TableRow>
                    {COLUMNS.map((label) => (
                      <TableHead key={label} scope="col" className="h-12 px-4 text-xs text-muted-foreground">
                        {label}
                      </TableHead>
                    ))}
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {models.map((model) => (
                    <TableRow key={model.artifact_id}>
                      <TableCell className="p-4">
                        <div className="font-medium">Artifact #{model.artifact_id}</div>
                        <div className="text-muted-foreground">{model.model_type}</div>
                      </TableCell>
                      <TableCell className="p-4">{model.feature_set}</TableCell>
                      <TableCell className="p-4 tabular-nums">{formatDate(model.trained_at)}</TableCell>
                      <TableCell className="p-4 tabular-nums">{formatMetric(model.model_accuracy)}</TableCell>
                      <TableCell className="p-4 tabular-nums">{formatMetric(model.model_precision)}</TableCell>
                      <TableCell className="p-4 tabular-nums">{formatMetric(model.model_recall)}</TableCell>
                      <TableCell className="p-4 tabular-nums">{formatMetric(model.model_f1)}</TableCell>
                      <TableCell className="p-4 tabular-nums">
                        {model.model_pr_auc === null ? "—" : model.model_pr_auc.toFixed(4)}
                      </TableCell>
                    </TableRow>
                  ))}
                </TableBody>
              </Table>
            </div>

            <p className="text-xs leading-[18px] text-muted-foreground">
              {models.length} available {models.length === 1 ? "artifact" : "artifacts"} · — = Not available
            </p>
          </>
        )}
      </section>

      <Card>
        <CardHeader>
          <CardTitle className="text-lg">Ready to evaluate a models?</CardTitle>
          <CardDescription>
            Choose an artifact in Run predictions, then set a desicion threshold for a new batch.
          </CardDescription>
        </CardHeader>
        <CardContent>
          <Link to="/" className="text-sm font-medium text-primary hover:underline">
            Go to Run predictions →
          </Link>
        </CardContent>
      </Card>
    </div >
  )
}
