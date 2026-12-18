import { useEffect, useState } from "react";
import type { RunStatus } from "../types";
import { subscribeToRunEvents } from "../api/runs";

export function useRunStatusStream(
  runID: number | null,
  onStatus: (status: RunStatus) => void
): string | null {
  const [streamError, setStreamError] = useState<string | null>(null)

  useEffect(() => {
    if (runID === null) return

    const eventSource = subscribeToRunEvents(runID)

    eventSource.addEventListener("run-status", (event) => {
      if (!(event instanceof MessageEvent)) return

      const status = JSON.parse(event.data) as RunStatus
      onStatus(status)

      if (status.status === "completed" || status.status === "failed") {
        eventSource.close()
      }
    })

    eventSource.onopen = () => setStreamError(null)
    eventSource.onerror = () => setStreamError("Connection interrupted. Trying to reconnect...")

    return () => eventSource.close()
  }, [runID, onStatus])

  return streamError
}
