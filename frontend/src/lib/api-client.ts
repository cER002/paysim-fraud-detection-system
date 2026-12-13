export class ApiError extends Error {
  readonly status: number

  constructor(status: number, message: string) {
    super(message)
    this.name = "ApiError"
    this.status = status
  }
}

const MAX_RETRIES = 3

function sleep(ms: number, signal?: AbortSignal | null) {
  return new Promise<void>((resolve, reject) => {
    if (signal?.aborted) {
      reject(signal.reason)
      return
    }

    const onAbort = () => {
      clearTimeout(timer)
      reject(signal?.reason)
    }
    const timer = setTimeout(() => {
      signal?.removeEventListener("abort", onAbort)
      resolve()
    }, ms)

    signal?.addEventListener("abort", onAbort, { once: true })
  })
}

async function fetchWithRetry(url: string, init?: RequestInit) {
  let response = await fetch(url, init)

  for (let attempt = 0; attempt < MAX_RETRIES && response.status === 429; attempt++) {
    const seconds = Number(response.headers.get('Retry-After') || 1)
    await sleep(seconds * 1000, init?.signal)
    response = await fetch(url, init)
  }

  return response
}

export async function requestJson<T>(url: string, init?: RequestInit): Promise<T> {
  const response = await fetchWithRetry(url, init)

  if (!response.ok) {
    const body = (await response.json().catch(() => null)) as {
      error?: unknown
    } | null
    const message =
      typeof body?.error === "string"
        ? body.error
        : `API request failed (${response.status} ${response.statusText})`

    throw new ApiError(response.status, message)
  }


  return (await response.json()) as T
}

