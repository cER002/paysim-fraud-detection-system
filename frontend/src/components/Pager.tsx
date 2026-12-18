import { Button } from "./ui/button"

type PagerProps = {
  skip: number
  pageSize: number
  total: number
  onSkipChange: (skip: number) => void
}

export function Pager({ skip, pageSize, total, onSkipChange }: PagerProps) {

  return (
    <div className="flex gap-4">
      <Button variant="outline" size="lg" disabled={skip === 0} onClick={() => onSkipChange(Math.max(0, skip - pageSize))}>
        ← Previous
      </Button>
      <Button variant="outline" size="lg" disabled={skip + pageSize >= total} onClick={() => onSkipChange(skip + pageSize)}>
        Next →
      </Button>
    </div>
  )
}
