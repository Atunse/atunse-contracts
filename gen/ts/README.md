# Atunse contracts for TypeScript

This package exports generated Protobuf types, OpenAPI types, and typed HTTP
client factories. It does not contain service implementations or credentials.

```typescript
import { createPlatformClient } from "@jamesadewara/atunse-contracts";

const platform = createPlatformClient({
  baseUrl: "https://platform.example",
  headers: { Authorization: `Bearer ${accessToken}` },
});
```

Use the browser `EventSource` helper for case event streams; normal JSON fetch
clients do not parse SSE. See [`docs/PUBLISHING.md`](../../docs/PUBLISHING.md)
for release and staging contract-test instructions.
