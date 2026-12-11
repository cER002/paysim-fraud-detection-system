import { uploadDataset } from "../api/datasets"
import type { SourceState } from "../types"
import { ApiError } from "@/lib/api-client"
import { useEffect, useRef, type ChangeEvent } from "react"
import { Button } from "@/components/ui/button"

type TransactionSourceProps = {
    value: SourceState
    onChange: (state: SourceState) => void
}

export function TransactionSource({ value, onChange }: TransactionSourceProps) {
    const fileInputRef = useRef<HTMLInputElement>(null)
    const uploadRef = useRef<AbortController | null>(null)

    useEffect(() => () => uploadRef.current?.abort(), [])

    function cancelUpload() {
        uploadRef.current?.abort()
        uploadRef.current = null
    }

    function openFilePicker() {
        fileInputRef.current?.click()
    }

    function selectSample() {
        cancelUpload()
        onChange({ kind: "sample" })
    }

    function selectUpload() {
        if (value.kind === "sample") onChange({ kind: "choose" })
    }

    async function handleFileChange(event: ChangeEvent<HTMLInputElement>) {
        const file = event.target.files?.[0]
        event.target.value = ""
        if (!file) return

        cancelUpload()
        const controller = new AbortController()
        uploadRef.current = controller
        onChange({ kind: "checking", fileName: file.name })

        try {
            const dataset = await uploadDataset(file, controller.signal)
            if (!controller.signal.aborted) onChange({ kind: "ready", dataset })
        } catch (error) {
            if (controller.signal.aborted) return
            onChange({
                kind: "invalid",
                message:
                    error instanceof ApiError
                        ? error.message
                        : "Could not upload the CSV. Check your connection and try again."
            })
        } finally {
            if (uploadRef.current === controller) uploadRef.current = null
        }
    }

    const isSample = value.kind === "sample"

    return (
        <fieldset className="space-y-3">
            <legend className="mb-2 text-sm font-medium">
                Transaction source
            </legend>
            <div className="grid grid-cols-2 gap-1 rounded-md bg-muted p-1">
                <Button
                    type="button"
                    variant={isSample ? "outline" : "ghost"}
                    aria-pressed={isSample}
                    onClick={selectSample}
                >
                    Sample data
                </Button>
                <Button
                    type="button"
                    variant={isSample ? "ghost" : "outline"}
                    aria-pressed={!isSample}
                    onClick={selectUpload}
                >
                    Upload CSV
                </Button>
            </div>

            <input
                ref={fileInputRef}
                type="file"
                accept=".csv,text/csv"
                className="hidden"
                onChange={handleFileChange}
            />

            <div aria-live="polite">
                {value.kind === "sample" && (
                    <p className="text-sm text-muted-foreground">
                        Uses the built-in PaySim dataset.
                    </p>
                )}

                {value.kind === "choose" && (
                    <div className="flex flex-col items-start gap-3 rounded-md border border-dashed border-border p-4">
                        <p className="text-sm text-muted-foreground">
                            A PaySim CSV with an <code>isFraud</code> column, up to 50 MiB.
                        </p>
                        <Button type="button" variant="outline" onClick={openFilePicker}>
                            Choose CSV
                        </Button>
                    </div>
                )}

                {value.kind === "checking" && (
                    <div className="rounded-md border border-border p-4">
                        <p className="truncate text-sm font-medium">
                            {value.fileName}
                        </p>
                        <p className="text-sm text-muted-foreground">
                            Checking CSV...
                        </p>
                    </div>
                )}

                {value.kind === "ready" && (
                    <div className="flex items-center justify-between gap-3 rounded-md border border-border p-4">
                        <div className="min-w-0">
                            <p className="truncate text-sm font-medium">
                                {value.dataset.original_filename ?? value.dataset.dataset_name}
                            </p>
                            <p className="text-sm text-muted-foreground">
                                {value.dataset.row_count.toLocaleString()} transactions ready
                            </p>
                        </div>
                        <Button type="button" variant="outline" size="sm" onClick={openFilePicker}>
                            Replace
                        </Button>
                    </div>
                )}

                {value.kind === "invalid" && (
                    <div className="flex flex-col items-start gap-3 rounded-md border border-destructive/40 p-4">
                        <p className="text-sm text-destructive" role="alert">
                            {value.message}
                        </p>
                        <Button type="button" variant="outline" onClick={openFilePicker}>
                            Choose another CSV
                        </Button>
                    </div>
                )}
            </div>
        </fieldset>
    )
}