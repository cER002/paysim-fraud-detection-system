export type TransactionRow = {
    transaction_id: number
    step: number
    type_name: string
    amount: number
    origin_account_id: string
    destination_account_id: string
    is_fraud: boolean
}

export type ListTransactionsResponse = {
    transactions: TransactionRow[]
    total_transactions: number
}

export type TransactionFilter = {
    typeName: string
    isFraud: string
}