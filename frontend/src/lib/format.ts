export function formatMetric(value: number | null): string {
  return value === null ? "—" : `${(value * 100).toFixed(2)}%`
}

const dataFormatter = new Intl.DateTimeFormat("en-GB", {
  day: "numeric",
  month: "short",
  year: "numeric",
})

export function formatDate(value: string): string {
  const date = new Date(value)
  return Number.isNaN(date.getTime()) ? "—" : dataFormatter.format(date)
}