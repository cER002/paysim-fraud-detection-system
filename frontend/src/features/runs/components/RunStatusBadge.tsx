import { Badge } from "@/components/ui/badge"
import type { RunState } from "../types"
import { HugeiconsIcon } from "@hugeicons/react"
import { Tick02Icon } from "@hugeicons/core-free-icons"

type RunStatusBadgeProps = {
    status: RunState
}

export function RunStatusBadge({ status }: RunStatusBadgeProps) {
    if (status == "completed") {
        return (
            <Badge variant="outline">
                <HugeiconsIcon icon={Tick02Icon} strokeWidth={2} data-icon="inline-start" />
                Completed
            </Badge>
        )
    }

    return (
        <Badge variant={status === "failed" ? "destructive" : "secondary"}>
            {status}
        </Badge>
    )
}