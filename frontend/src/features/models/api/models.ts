import { requestJson } from "@/lib/api-client";
import type { ListModelsResponse, ModelArtifact } from "../types";

export async function getModels(signal?: AbortSignal): Promise<ModelArtifact[]> {
  const res = await requestJson<ListModelsResponse>("/api/v1/models", { signal });
  return res.models;
}
