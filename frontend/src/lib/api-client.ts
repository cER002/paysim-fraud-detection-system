export class ApiError extends Error {
  readonly status: number

  constructor(status: number, message: string) {
    super(message)
    this.name = "ApiError"
    this.status = status
  }
}

export async function requestJson<T>(url: string, init?: RequestInit): Promise<T> {
  const response = await fetch(url, init)

  if (!response.ok) {
    const body = (await response.json().catch(() => null)) as {
      error?: unknown } | null
    const message =
      typeof body?.error === "string"
      ? body.error
      : `API request failed (${response.status} ${response.statusText})`
    
    throw new ApiError(response.status, message)
  }

  return (await response.json()) as T
}

