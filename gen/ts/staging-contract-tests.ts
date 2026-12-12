import { createControlPlaneClient, createMediaClient, createPlatformClient } from "./clients.js";

export interface StagingContractTestConfig {
  environment: string;
  controlPlaneUrl: string;
  controlPlaneToken: string;
  platformUrl: string;
  platformToken: string;
  mediaUrl: string;
  mediaToken: string;
  mediaId: string;
}

export interface StagingContractTestResult {
  service: string;
  path: string;
  status: number;
}

function validateHttpsUrl(value: string, name: string): string {
  let url: URL;
  try {
    url = new URL(value);
  } catch {
    throw new Error(`${name} must be a valid HTTPS URL`);
  }
  if (url.protocol !== "https:" || url.username || url.password || url.search || url.hash) {
    throw new Error(`${name} must be an HTTPS URL without credentials, query, or fragment`);
  }
  if (url.hostname.endsWith(".example")) {
    throw new Error(`${name} must point to a real staging host, not a documentation placeholder`);
  }
  return url.toString().replace(/\/$/, "");
}

function requireValue(value: string, name: string): string {
  if (!value.trim()) {
    throw new Error(`${name} is required`);
  }
  return value;
}

function requireSuccessfulResponse(
  service: string,
  path: string,
  status: number,
): StagingContractTestResult {
  if (status < 200 || status >= 300) {
    throw new Error(`${service} ${path} returned HTTP ${status}`);
  }
  return { service, path, status };
}

export async function runStagingContractTests(
  config: StagingContractTestConfig,
): Promise<StagingContractTestResult[]> {
  if (config.environment !== "staging") {
    throw new Error("Set ATUNSE_CONTRACT_ENV=staging to enable live contract tests");
  }
  const controlPlane = createControlPlaneClient({
    baseUrl: validateHttpsUrl(config.controlPlaneUrl, "ATUNSE_CONTROL_PLANE_URL"),
    headers: { Authorization: `Bearer ${requireValue(config.controlPlaneToken, "ATUNSE_CONTROL_PLANE_TOKEN")}` },
  });
  const platform = createPlatformClient({
    baseUrl: validateHttpsUrl(config.platformUrl, "ATUNSE_PLATFORM_URL"),
    headers: { Authorization: `Bearer ${requireValue(config.platformToken, "ATUNSE_PLATFORM_TOKEN")}` },
  });
  const media = createMediaClient({
    baseUrl: validateHttpsUrl(config.mediaUrl, "ATUNSE_MEDIA_URL"),
    headers: { Authorization: `Bearer ${requireValue(config.mediaToken, "ATUNSE_MEDIA_TOKEN")}` },
  });
  if (!/^[0-9a-f]{8}-[0-9a-f]{4}-[1-8][0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/i.test(config.mediaId)) {
    throw new Error("ATUNSE_STAGING_MEDIA_ID must be a UUID for a staging media object");
  }

  const results: StagingContractTestResult[] = [];
  const cases = await controlPlane.GET("/v1/cases");
  results.push(requireSuccessfulResponse("control-plane", "GET /v1/cases", cases.response.status));

  const currentUser = await platform.GET("/v1/me");
  results.push(requireSuccessfulResponse("platform", "GET /v1/me", currentUser.response.status));

  const mediaObject = await media.GET("/v1/media/{mediaId}", {
    params: { path: { mediaId: config.mediaId } },
  });
  results.push(requireSuccessfulResponse("media", "GET /v1/media/{mediaId}", mediaObject.response.status));

  return results;
}
