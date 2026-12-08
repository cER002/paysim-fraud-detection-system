export class ApiError extends Error {
  readonly status: number

  constructor(status: number, statusText: string) {
    super(`API request failed (${status} ${statusText})`)
    this.name = "ApiError"
    this.status = status
  }
}

export async function requestJson<T>(url: string, init?: RequestInit): Promise<T> {
  const response = await fetch(url, init)

  if (!response.ok) {
    throw new ApiError(response.status, response.statusText)
  }

  return (await response.json()) as T
}

