import { getDatasets } from "@/features/datasets"
import { getModels, type ModelArtifact } from "@/features/models"
import { ConfigureRunForm, LatestRunPanel, useRunStatusStream, type RunStatus } from "@/features/runs"
import { useEffect, useState } from "react"

export default function RunPredictionsPage() {
  const [models, setModels] = useState<ModelArtifact[]>([])
  const [isLoadingModels, setIsLoadingModels] = useState(true)
  const [modelsError, setModelsError] = useState<string | null>(null)
  const [builtinDatasetId, setBuiltinDatasetId] = useState<number | null>(null)
  const [latestRun, setLatestRun] = useState<RunStatus | null>(null)
  const [createdRunId, setCreatedRunId] = useState<number | null>(null)
  const streamError = useRunStatusStream(createdRunId, setLatestRun)

  function handleRunCreated(runID: number) {
    setCreatedRunId(runID)
    setLatestRun(null)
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
        <ConfigureRunForm
          isLoadingModels={isLoadingModels}
          models={models}
          modelsError={modelsError}
          builtinDatasetId={builtinDatasetId}
          onRunCreated={handleRunCreated}
        />
        <LatestRunPanel
          latestRun={latestRun}
          createdRunId={createdRunId}
          modelName={models.find((model) => model.artifact_id === latestRun?.artifact_id)?.model_type ?? null}
          streamError={streamError}
        />
      </div>
    </div>
  )
}
