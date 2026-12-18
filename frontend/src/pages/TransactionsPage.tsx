import { Button } from "@/components/ui/button"
import { Card, CardContent } from "@/components/ui/card"
import { Label } from "@/components/ui/label"
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select"
import { getDatasets, type Dataset } from "@/features/datasets"
import { listTransactions, TransactionList, type ListTransactionsResponse } from "@/features/transactions"
import { useEffect, useState } from "react"

const PAGE_SIZE = 20

const TYPE_OPTIONS = [
  { value: "all", label: "All types" },
  { value: "CASH_IN", label: "CASH IN" },
  { value: "CASH_OUT", label: "CASH OUT" },
  { value: "DEBIT", label: "DEBIT" },
  { value: "TRANSFER", label: "TRANSFER" },
  { value: "PAYMENT", label: "PAYMENT" },
]

const FRAUD_OPTIONS = [
  { value: "all", label: "All labels" },
  { value: "true", label: "Fraud" },
  { value: "false", label: "Not Fraud" },
]

function datasetLabel(dataset: Dataset): string {
  return dataset.source_type === "builtin"
    ? "Paysim sample data"
    : `${dataset.dataset_name} · #${dataset.dataset_id}`
}

type FilterSelectProps = {
  id: string
  label: string
  value: string
  options: { value: string; label: string }[]
  onChange: (value: string) => void
}

function FilterSelect({ id, label, value, options, onChange }: FilterSelectProps) {
  return (
    <div className="space-y-2">
      <Label htmlFor={id}>{label}</Label>
      <Select value={value} onValueChange={(next) => { if (next !== null && next !== value) onChange(next) }}>
        <SelectTrigger id={id} className="w-full">
          <SelectValue>
            {options.find((option) => option.value === value)?.label ?? "Loading..."}
          </SelectValue>
        </SelectTrigger>
        <SelectContent>
          {options.map((option) => (
            <SelectItem key={option.value} value={option.value}>
              {option.label}
            </SelectItem>
          ))}
        </SelectContent>
      </Select>
    </div>
  )
}

type StateMessageProps = {
  title: string
  description: string
  action?: { label: string; onClick: () => void }
  role?: "alert"
}

function StateMessage({ title, description, action, role }: StateMessageProps) {
  return (
    <div role={role} className="space-y-2 rounded-lg border border-border p-5">
      <h3 className="text-lg leading-[26px] font-semibold">{title}</h3>
      <p className="text-sm leading-[22px] text-muted-foreground">{description}</p>
      {action && (
        <Button
          type="button"
          variant="outline"
          size="lg"
          onClick={action.onClick}
        >
          {action.label}
        </Button>
      )}
    </div>
  )
}

export default function TransactionsPage() {
  const [datasets, setDatasets] = useState<Dataset[]>([])
  const [datasetId, setDatasetId] = useState<number | null>(null)
  const [typeName, setTypeName] = useState("all")
  const [isFraud, setIsFraud] = useState("all")
  const [skip, setSkip] = useState(0)
  const [response, setResponse] = useState<ListTransactionsResponse | null>(null)
  const [isLoading, setIsLoading] = useState(true)
  const [error, setError] = useState<string | null>(null)
  const [reloadCount, setReloadCount] = useState(0)

  const transactions = response?.transactions ?? []
  const total = response?.total_transactions ?? 0
  const isFiltered = typeName !== "all" || isFraud !== "all"

  useEffect(() => {
    const controller = new AbortController()

    async function loadDatasets() {
      try {
        const loadedDatasets = await getDatasets(controller.signal)
        setDatasets(loadedDatasets)
        setDatasetId(
          (current) =>
            current ?? loadedDatasets.find((dataset) => dataset.source_type === "builtin")?.dataset_id ?? null
        )
      } catch (error: unknown) {
        if (error instanceof DOMException && error.name === "AbortError") return

        setError(error instanceof Error ? error.message : "Could not load datasets")
        setIsLoading(false)
      }
    }

    void loadDatasets()

    return () => controller.abort()
  }, [reloadCount])

  useEffect(() => {
    if (datasetId === null) return

    const controller = new AbortController()

    async function loadPage(id: number) {
      setIsLoading(true)
      setError(null)

      try {
        const loadedTransactions = await listTransactions(id, { typeName, isFraud }, PAGE_SIZE, skip, controller.signal)
        setResponse(loadedTransactions)
      } catch (error: unknown) {
        if (error instanceof DOMException && error.name === "AbortError") return

        setError(error instanceof Error ? error.message : "Could not load transactions")
      } finally {
        if (!controller.signal.aborted) (
          setIsLoading(false)
        )
      }
    }

    void loadPage(datasetId)

    return () => controller.abort()
  }, [datasetId, typeName, isFraud, skip, reloadCount])

  function retry() {
    setError(null)
    setIsLoading(true)
    setReloadCount((count) => count + 1)
  }

  function clearFilters() {
    setTypeName("all")
    setIsFraud("all")
    setSkip(0)
  }

  return (
    <div className="space-y-7">
      <section aria-labelledby="page-title" className="space-y-2">
        <h1 id="page-title" className="text-[32px] leading-10 font-semibold">Transactions</h1>
        <p className="text-sm leading-[22px] text-muted-foreground">
          Browse PaySim transactions by dataset. type, and recorded fraud label.
        </p>
      </section>

      <Card>
        <CardContent className="space-y-4">
          <div className="grid gap-4 lg:grid-cols-3">
            <FilterSelect
              id="dataset"
              label="Dataset"
              value={datasetId === null ? "" : String(datasetId)}
              options={datasets.map((dataset) => ({
                value: String(dataset.dataset_id),
                label: datasetLabel(dataset),
              }))}
              onChange={(value) => {
                setDatasetId(Number(value))
                setSkip(0)
              }}
            />
            <FilterSelect
              id="type"
              label="Transaction Type"
              value={typeName}
              options={TYPE_OPTIONS}
              onChange={(value) => {
                setTypeName(value)
                setSkip(0)
              }}
            />
            <FilterSelect
              id="fraud"
              label="Ground Truth"
              value={isFraud}
              options={FRAUD_OPTIONS}
              onChange={(value) => {
                setIsFraud(value)
                setSkip(0)
              }}
            />
          </div>
          <p className="text-xs leading-[18px] text-muted-foreground">
            Ground truth is the dataset's fraud label, not a model prediction.
          </p>
        </CardContent>
      </Card>

      <section aria-labelledby="records-title" className="space-y-4">
        <h2 id="records-title" className="text-lg leading-[26px] font-semibold">Dataset records</h2>

        {isLoading ? (
          <div className="space-y-2 rounded-lg border-border p-5" aria-live="polite">
            <h3 className="text-lg leading-[26px] font-semibold">Loading transactions...</h3>
          </div>
        ) : error ? (
          <StateMessage
            role="alert"
            title="Couldn't load transactions"
            description={error}
            action={{ label: "Try again", onClick: retry }}
          />
        ) : transactions.length === 0 ? (
          isFiltered ? (
            <StateMessage
              title="No matching transactions"
              description="Choose a different type or label"
              action={{ label: "Clear labels", onClick: clearFilters }}
            />
          ) : (
            <StateMessage title="No transactions" description="This dataset has no transactions to browse." />
          )
        ) : (
          <>
            <TransactionList transactions={transactions} />
            <div className="flex flex-col items-start gap-3 lg:flex-row lg:items-center lg:justify-between">
              <p className="text-xs leading-[18px] text-muted-foreground" aria-live="polite">
                Showing {(skip + 1).toLocaleString()}–{(skip + transactions.length).toLocaleString()} of{" "} {total.toLocaleString()}
              </p>
              <div className="flex gap-2">
                <Button variant="outline" size="lg" disabled={skip === 0} onClick={() => setSkip(Math.max(0, skip - PAGE_SIZE))}>
                  ← Previous
                </Button>
                <Button variant="outline" size="lg" disabled={skip + PAGE_SIZE > total} onClick={() => setSkip(skip + PAGE_SIZE)}>
                  Next →
                </Button>
              </div>
            </div>
          </>
        )}
      </section>
    </div>
  )
}
