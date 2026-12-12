import { createPlatformClient } from "@jamesadewara/atunse-contracts";
import type { components } from "@jamesadewara/atunse-contracts/openapi/platform";
import type { Money } from "@jamesadewara/atunse-contracts/proto/core/v1/types_pb";

const client = createPlatformClient({ baseUrl: "https://platform.atunse.example" });
const exampleProfile: components["schemas"]["Profile"] = {
  userId: "ef913cb1-23a5-43d6-a93d-23775122a891",
  email: "owner@example.test",
  displayName: "Atunse owner",
  emailVerified: true,
};
type CoreMoney = Money;

void client;
void exampleProfile;
