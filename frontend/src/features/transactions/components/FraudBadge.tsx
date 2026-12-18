import { Badge } from "@/components/ui/badge";
import { cn } from "@/lib/utils";

export function FraudBadge({ isFraud }: { isFraud: boolean }) {
  return (
    <Badge variant="secondary" className={cn(isFraud && "text-destructive")}>
      {isFraud ? "Fraud" : "Not Fraud"}
    </Badge>
  )
}
