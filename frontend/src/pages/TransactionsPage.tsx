import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import { Card, CardContent } from "@/components/ui/card"
import { Label } from "@/components/ui/label"
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select"
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table"
import { getDatasets, type Dataset } from "@/features/datasets"
import { listTransactions, type ListTransactionsResponse } from "@/features/transactions"
import { cn } from "@/lib/utils"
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

const HEAD_CLASS = "h-12 px-4 text-xs text-muted-foreground"

function datasetLabel(dataset: Dataset): string {
    return dataset.source_type === "builtin"
        ? "Paysim sample data"
        : `${dataset.dataset_name} · #${dataset.dataset_id}`
}

function formatAmount(value: number): string {
    return value.toLocaleString("en-GB", { minimumFractionDigits: 2, maximumFractionDigits: 2 })
}

function FraudBadge({ isFraud }: { isFraud: boolean }) {
    return (
        <Badge variant="secondary" className={cn(isFraud && "text-destructive")}>
            {isFraud ? "Fraud" : "Not Fraud"}
        </Badge>
    )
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
                        <div className="hidden overflow-hidden rounded-lg border border-border lg:block">
                            <Table>
                                <TableHeader className="bg-muted">
                                    <TableRow>
                                        <TableHead scope="col" className={HEAD_CLASS}>Transaction type</TableHead>
                                        <TableHead scope="col" className={HEAD_CLASS}>Origin Account</TableHead>
                                        <TableHead scope="col" className={HEAD_CLASS}>Destination Account</TableHead>
                                        <TableHead scope="col" className={cn(HEAD_CLASS, "text-right")}>Amount</TableHead>
                                        <TableHead scope="col" className={HEAD_CLASS}>Label</TableHead>
                                    </TableRow>
                                </TableHeader>
                                <TableBody>
                                    {transactions.map((transaction) => (
                                        <TableRow key={transaction.transaction_id}>
                                            <TableCell className="p-4 font-medium">{transaction.type_name}</TableCell>
                                            <TableCell className="p-4">{transaction.origin_account_id}</TableCell>
                                            <TableCell className="p-4">{transaction.destination_account_id}</TableCell>
                                            <TableCell className="p-4 text-right tabular-nums">{formatAmount(transaction.amount)}</TableCell>
                                            <TableCell className="p-4">
                                                <FraudBadge isFraud={transaction.is_fraud} />
                                            </TableCell>
                                        </TableRow>
                                    ))}
                                </TableBody>
                            </Table>
                        </div>

                        <ul className="space-y-3 lg:hidden">
                            {transactions.map((transaction) => (
                                <li key={transaction.transaction_id} className="space-y-3 rounded-lg border border-border p-4">
                                    <div className="flex items-center justify-between gap-2">
                                        <p className="text-sm font-medium">{transaction.type_name}</p>
                                        <FraudBadge isFraud={transaction.is_fraud} />
                                    </div>
                                    <dl className="grid grid-cols-[1fr_auto] items-center gap-x-2 gap-y-1 text-sm">
                                        <dt className="text-xs text-muted-foreground">Amount</dt>
                                        <dd className="text-right tabular-nums">{formatAmount(transaction.amount)}</dd>
                                        <dt className="text-xs text-muted-foreground">Origin</dt>
                                        <dd className="text-right">{transaction.origin_account_id}</dd>
                                        <dt className="text-xs text-muted-foreground">Destination</dt>
                                        <dd className="text-right">{transaction.destination_account_id}</dd>
                                    </dl>
                                </li>
                            ))}
                        </ul>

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