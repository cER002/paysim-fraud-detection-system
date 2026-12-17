import { Link } from "react-router";

export default function NotFoundPage() {
  return (
    <div className="flex min-h-[60svh] flex-col items-center justify-center gap-3 text-center">
      <p className="text-sm text-muted-foreground">Page not found</p>
      <Link to="/" className="text-sm font-medium text-primary hover:underline">
        Back to Run predictions
      </Link>
    </div>
  )
}
