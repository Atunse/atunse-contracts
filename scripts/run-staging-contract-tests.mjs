import { runStagingContractTests } from "../gen/ts/dist/staging-contract-tests.js";

const results = await runStagingContractTests({
  environment: process.env.ATUNSE_CONTRACT_ENV ?? "",
  controlPlaneUrl: process.env.ATUNSE_CONTROL_PLANE_URL ?? "",
  controlPlaneToken: process.env.ATUNSE_CONTROL_PLANE_TOKEN ?? "",
  platformUrl: process.env.ATUNSE_PLATFORM_URL ?? "",
  platformToken: process.env.ATUNSE_PLATFORM_TOKEN ?? "",
  mediaUrl: process.env.ATUNSE_MEDIA_URL ?? "",
  mediaToken: process.env.ATUNSE_MEDIA_TOKEN ?? "",
  mediaId: process.env.ATUNSE_STAGING_MEDIA_ID ?? "",
});

for (const result of results) {
  console.log(`PASS ${result.service} ${result.path} (${result.status})`);
}
