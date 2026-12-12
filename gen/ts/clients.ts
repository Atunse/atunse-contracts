import createClient from "openapi-fetch";
import type { paths as ControlPlanePaths } from "./openapi-control-plane.js";
import type { paths as MediaPaths } from "./openapi-media.js";
import type { paths as PlatformPaths } from "./openapi-platform.js";

type ControlPlaneClientOptions = Parameters<typeof createClient<ControlPlanePaths>>[0];
type PlatformClientOptions = Parameters<typeof createClient<PlatformPaths>>[0];
type MediaClientOptions = Parameters<typeof createClient<MediaPaths>>[0];

export const createControlPlaneClient = (options?: ControlPlaneClientOptions) =>
  createClient<ControlPlanePaths>(options);

export const createPlatformClient = (options?: PlatformClientOptions) =>
  createClient<PlatformPaths>(options);

export const createMediaClient = (options?: MediaClientOptions) =>
  createClient<MediaPaths>(options);

export function createCaseEventSource(
  baseUrl: string,
  caseId: string,
  streamToken: string,
  afterSequence?: number,
): EventSource {
  const url = new URL(`/v1/cases/${encodeURIComponent(caseId)}/events`, baseUrl);
  url.searchParams.set("streamToken", streamToken);
  if (afterSequence !== undefined) {
    url.searchParams.set("afterSequence", String(afterSequence));
  }
  return new EventSource(url);
}
