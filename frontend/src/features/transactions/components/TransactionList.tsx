import { cn } from "@/lib/utils"
import type { TransactionRow } from "../types"
import { FraudBadge } from "./FraudBadge"
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table"

const HEAD_CLASS = "h-12 px-4 text-xs text-muted-foreground"

function formatAmount(value: number): string {
  return value.toLocaleString("en-GB", { minimumFractionDigits: 2, maximumFractionDigits: 2 })
}

type TransactionListProps = {
  transactions: TransactionRow[]
}

export function TransactionList({ transactions }: TransactionListProps) {
  return (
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
    </>
  )
}
