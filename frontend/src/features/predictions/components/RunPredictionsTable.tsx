import { useEffect, useState } from "react"
import type { FlagFilter, ListRunPredictionsResponse } from "../types"
import { listRunPredictions } from "../api/predictions"
import { Button } from "@/components/ui/button"
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table"
import { cn } from "@/lib/utils"
import { ToggleGroup, ToggleGroupItem } from "@/components/ui/toggle-group"

const PAGE_SIZE = 10

const FLAG_OPTIONS: { value: FlagFilter; label: string }[] = [
    { value: "all", label: "All" },
    { value: "true", label: "Flagged" },
    { value: "false", label: "Not Flagged" },
]

type RunPredictionsTableProps = {
    runID: number
}

export function RunPredictionsTable({ runID }: RunPredictionsTableProps) {
    const [response, setResponse] = useState<ListRunPredictionsResponse | null>(null)
    const [skip, setSkip] = useState(0)
    const [reloadCount, setRealoadCount] = useState(0)
    const [isLoading, setIsLoading] = useState(true)
    const [error, setError] = useState<string | null>(null)
    const [flagged, setFlagged] = useState<FlagFilter>("all")

    const predictions = response?.predictions ?? []
    const totalPredictions = response?.total_predictions ?? 0
    const firstRow = totalPredictions === 0 ? 0 : skip + 1
    const lastRow = skip + predictions.length
    const canGoNext = skip + PAGE_SIZE < totalPredictions

    function handleFlagChange(next: string[]) {
        if (next.length === 0) return

        setFlagged(next[0] as FlagFilter)
        setSkip(0)
    }

    useEffect(() => {
        const controller = new AbortController()

        async function loadPage() {
            setIsLoading(true)
            setError(null)

            try {
                const loaded = await listRunPredictions(runID, flagged, PAGE_SIZE, skip, controller.signal)
                setResponse(loaded)
            } catch (error: unknown) {
                if (error instanceof DOMException && error.name === "AbortError") return

                setError(error instanceof Error ? error.message : "Could not load predictions.")
            } finally {
                if (!controller.signal.aborted) {
                    setIsLoading(false)
                }
            }
        }

        void loadPage()

        return () => controller.abort()
    }, [runID, flagged, skip, reloadCount])

    return (
        <section aria-labelledby="predictions-title" className="space-y-6">
            <div className="flex flex-col gap-4 md:flex-row md:items-center md:justify-between md:gap-6">
                <div className="space-y-2">
                    <h2 id="predictions-title" className="text-lg leading-[26px] font-semibold">Transaction predictions</h2>
                    <p className="text-sm leading-[22px] text-muted-foreground">
                        Ground truth is the known label. Model flag uses this run's threshold. Probability is the model's estimate of fraud.
                    </p>
                </div>
                <div className="flex shrink-0 flex-wrap items-center gap-2">
                    <span id="flag-filter-label" className="text-sm font-medium text-muted-foreground">Model flag</span>
                    <ToggleGroup
                        aria-labelledby="flag-filter-label"
                        variant="outline"
                        size="lg"
                        value={[flagged]}
                        onValueChange={handleFlagChange}
                    >
                        {FLAG_OPTIONS.map((option) => (
                            <ToggleGroupItem
                                key={option.value}
                                value={option.value}
                                className="px-4 aria-pressed:border-primary aria-pressed:bg-primary aria-pressed:text-primary-foreground aria-pressed:hover:bg-primary aria-pressed:hover:text-primary-foreground"
                            >
                                {option.label}
                            </ToggleGroupItem>
                        ))}
                    </ToggleGroup>
                </div>
            </div>

            {isLoading ? (
                <p className="text-sm text-muted-foreground" aria-live="polite">Loading predictions...</p>
            ) : error ? (
                <div className="flex flex-wrap items-center gap-4" role="alert">
                    <p className="text-sm text-destructive">Could not load predictions: {error}</p>
                    <Button variant="outline" onClick={() => setRealoadCount((count) => count + 1)}>
                        Try again
                    </Button>
                </div>
            ) : predictions.length === 0 ? (
                <p className="rounded-lg border border-border p-6 text-sm text-muted-foreground">No predictions for this run yet.</p>
            ) : (
                <>
                    <div className="overflow-hidden rounded-lg border border-border">
                        <Table className="min-w-[640px]">
                            <TableHeader className="bg-muted">
                                <TableRow>
                                    <TableHead scope="col" className="h-12 px-4 text-xs text-muted-foreground">ID</TableHead>
                                    <TableHead scope="col" className="h-12 px-4 text-xs text-muted-foreground">Ground truth</TableHead>
                                    <TableHead scope="col" className="h-12 px-4 text-xs text-muted-foreground">Model flag</TableHead>
                                    <TableHead scope="col" className="h-12 px-4 text-xs text-muted-foreground">Fraud probability</TableHead>
                                </TableRow>
                            </TableHeader>
                            <TableBody>
                                {predictions.map((prediction) => (
                                    <TableRow key={prediction.transaction_id}>
                                        <TableCell className="p-4 tabular-nums">{prediction.transaction_id}</TableCell>
                                        <TableCell className={cn("p-4", prediction.is_fraud && "font-medium text-destructive")}>
                                            {prediction.is_fraud ? "Fraud" : "Legit"}
                                        </TableCell>
                                        <TableCell className={cn("p-4", prediction.is_flagged && "font-medium text-destructive")}>
                                            {prediction.is_flagged ? "Flagged" : "Not flagged"}
                                        </TableCell>
                                        <TableCell className="p-4 tabular-nums">
                                            {prediction.confidence === null ? "—" : prediction.confidence.toFixed(4)}
                                        </TableCell>
                                    </TableRow>
                                ))}
                            </TableBody>
                        </Table>
                    </div>

                    <div className="flex flex-wrap items-center justify-between gap-4">
                        <p className="text-sm text-muted-foreground" aria-live="polite">
                            Showing {firstRow.toLocaleString()} - {lastRow.toLocaleString()} of{" "} {totalPredictions.toLocaleString()} · {PAGE_SIZE} per page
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
    )
}