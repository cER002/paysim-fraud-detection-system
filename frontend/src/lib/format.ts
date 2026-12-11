export function formatMetric(value: number | null): string {
  return value === null ? "—" : `${(value * 100).toFixed(2)}%`
}
