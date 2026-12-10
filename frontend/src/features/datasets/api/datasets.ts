import { requestJson } from "@/lib/api-client";
import type { Dataset, ListDatasetResponse } from "../types";

export async function getDatasets(signal?: AbortSignal): Promise<Dataset[]> {
  const res = await requestJson<ListDatasetResponse>("/api/v1/datasets", { signal })
  return res.datasets
}

export async function uploadDataset(file: File, signal?: AbortSignal): Promise<Dataset> {
  const formData = new FormData()
  formData.append("file", file)

  return requestJson<Dataset>("/api/v1/datasets", {
    method: "POST",
    body: formData,
    signal,
  })
}
