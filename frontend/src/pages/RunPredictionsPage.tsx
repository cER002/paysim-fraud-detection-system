export default function RunPredictionsPage() {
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
        <section
          aria-labelledby="configure-title"
          className="rounded-lg border border-border bg-background p-6"
        >
          <h2
            id="configure-title" className="text-lg leading-[26px] font-semibold">
              Configure a run
          </h2>
        </section>

        <section
          aria-labelledby="latest-title"
          className="rounded-lg border border-border bg-background p-6"
        >
          <h2 id="lateset-title" className="text-lg leading-[26px] font-semibold">
            Latest run
          </h2>
        </section>
      </div>
    </div>
  )
}
