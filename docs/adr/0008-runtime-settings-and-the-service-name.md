---
status: accepted
---

# Runtime settings use the Java agent's names, and the service name comes from the main package

Decided on 2026-12-09 with Luke, in the chunk 1 grilling.

The runtime reads environment variables with the Java agent's names: `OTHERLODE_SERVICE_NAME`, `OTHERLODE_SERVICE_NAMESPACE`, `OTHERLODE_SERVICE_VERSION`, `OTHERLODE_SERVICE_INSTANCE_ID`, `OTHERLODE_ENVIRONMENT`, `OTHERLODE_EXPORT_URL`, `OTHERLODE_AUTH_TOKEN`, `OTHERLODE_FLUSH_INTERVAL_SECONDS`, `OTHERLODE_ENABLED` and `OTHERLODE_TEST_RUN`, plus OpenTelemetry's `OTEL_SERVICE_NAME` and `OTEL_RESOURCE_ATTRIBUTES`. The Java agent's JVM-only settings have no Go form. Go has no system properties or argument string.

With no service name set, the runtime takes the last element of the main package's import path from build info, so `example.com/shop/cmd/orders-api` gives `orders-api`, and falls back to `unknown_service:go`.

## Considered options

- **The executable's file name,** as OpenTelemetry's Go SDK does. Rejected: in containers it is often a generic `app` or `server`, and it changes when the binary is renamed.
- **No detection.** Rejected: every unnamed service would share one name.
