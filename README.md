# Azure Application Gateway Health Exporter
Azure Application Gateway Health Exporter provides Prometheus metrics for monitoring the health of backends associated with Azure Application Gateways.

While Azure Monitor provides metrics for Application Gateway performance and availability, it does not expose the health status of individual backends as metrics. This makes identifying and alerting on unhealthy backend instances challenging.

This exporter bridges that gap by polling the Azure Application Gateway Backend Health API and translating backend health information into Prometheus metrics, allowing existing Prometheus-based monitoring systems to track backend availability and detect unhealthy instances.

## Features
- **Backend health monitoring:** Exposes individual Azure Application Gateway backend health statuses as Prometheus metrics.
- **Multiple Application Gateways:** Monitor multiple Application Gateways across Azure subscriptions.
- **Flexible authentication:** Supports Azure CLI, managed identity, and service principal authentication.
- **Configurable polling:** Control polling intervals, timeouts, and concurrency.
- **Background polling:** Collects backend health information independently of Prometheus scrape requests.
- **In-memory caching:** Serves cached health information to Prometheus without querying Azure on every scrape.
- **YAML configuration:** Configure gateways, authentication profiles, and polling behaviour through a YAML file.

## Installation

Build from source using Go 1.27 or later:

```sh
git clone https://github.com/jackwilde/agw-health-exporter.git
cd agw-health-exporter
go build -o agw-health-exporter ./cmd/agw-health-exporter
```

The Azure identity used for each gateway must have permission to call `Microsoft.Network/applicationGateways/backendhealth/action` on that gateway.

## Configuration

By default, the exporter reads `./config.yaml` from its working directory. Set `CONFIG_FILE` to use a different path.

Start with `config.example.yaml`, replacing the example gateway details and keeping the authentication profiles you need:

```sh
cp config.example.yaml config.yaml
```

All configured authentication profiles are resolved and initialised at startup, even if a gateway does not use them. Remove unused profiles or supply their required values. `config.yaml` is ignored by Git; avoid committing secrets.

### Server Configuration

| Setting | Default | Description |
| --- | --- | --- |
| `listen_address` | `127.0.0.1` | Address on which the HTTP server listens. |
| `port` | `9090` | HTTP port, from 1 to 65535. |

The default address accepts local connections only. Change it if Prometheus needs to scrape the exporter remotely, and restrict access as appropriate.

### Poller Configuration

| Setting | Default | Description |
| --- | --- | --- |
| `interval_seconds` | `30` | Time between poll cycles; 15 to 3600 seconds. |
| `timeout_seconds` | The smaller of `interval_seconds - 1` and `60` | Timeout for each gateway request; at least 1 second and less than the interval. |
| `concurrency` | `5` | Maximum number of gateways polled concurrently; 1 to 20. |
| `cache_ttl_seconds` | Twice the poll interval | Maximum age of cached backend health metrics; at least the poll interval. |

An omitted setting or a value of `0` uses the default. Polling begins immediately at startup and continues in the background.

### Azure Configuration

#### Environment Variables and Files

The exporter resolves `env:` and `file:` references when it starts, before validating the configuration. These references can be used for authentication identifiers and secrets (`tenant_id`, `client_id`, `client_secret`, `object_id`, and `resource_id`) and for application gateway fields.

- `env:VARIABLE_NAME` reads the value of an environment variable.
- `file:/path/to/file` reads the contents of a file and removes trailing newlines.

The referenced variable or file must exist and contain a value, otherwise startup fails. Values are read at startup; restart the exporter to pick up changes.

For example:

```yaml
azure:
  auth:
    production:
      type: service_principal
      tenant_id: "env:AZURE_TENANT_ID"
      client_id: "env:AZURE_CLIENT_ID"
      client_secret: "file:/run/secrets/azure-client-secret"
```

#### Azure Authentication

Define named profiles under `azure.auth`. Each gateway references a profile by name.

- **Azure CLI:** Set `type: azure_cli` and sign in with `az login` on the host running the exporter.
- **Service principal:** Set `type: service_principal` and provide `tenant_id`, `client_id`, and `client_secret`.
- **Managed identity:** Set `type: managed_identity`. Omit identifiers for a system-assigned identity, or provide one of `client_id`, `object_id`, or `resource_id` for a user-assigned identity.
- **Workload identity:** Set `type: workload_identity`. Configure `AZURE_TENANT_ID`, `AZURE_CLIENT_ID`, and `AZURE_FEDERATED_TOKEN_FILE` in the workload identity environment.

#### Application Gateways

Add one or more gateways under `azure.application_gateways`. Each requires a `name`, `resource_group`, `subscription_id`, and the name of an `auth_profile` defined above.

```yaml
azure:
  auth:
    azure-cli:
      type: azure_cli
    workload-identity:
      type: workload_identity
  application_gateways:
    - name: "example-agw"
      resource_group: "example-rg"
      subscription_id: "00000000-0000-0000-0000-000000000000"
      auth_profile: workload-identity
```

Gateways may share a name if their resource group or subscription differs. All gateway metrics include `gateway`, `resource_group`, and `subscription_id` labels.

## Usage

After configuring a gateway and authentication, start the exporter:

```sh
./agw-health-exporter
```

To select another config file:

```sh
CONFIG_FILE=/path/to/config.yaml ./agw-health-exporter
```

Scrape `http://127.0.0.1:9090/metrics`, adjusting the address and port to match your server configuration. For example:

```yaml
scrape_configs:
  - job_name: "agw-health-exporter"
    static_configs:
      - targets: ["127.0.0.1:9090"]
```

Send `SIGINT` or `SIGTERM` to stop the HTTP server and background poller.

## Metrics

| Metric | Labels | Description |
| --- | --- | --- |
| `azure_appgw_backend_health` | `gateway`, `resource_group`, `subscription_id`, `backend_pool`, `http_settings`, `address` | Backend health: `1` for Healthy, `0` for Unhealthy, and `2` for Unknown. |
| `azure_appgw_collection_success` | `gateway`, `resource_group`, `subscription_id` | `1` when the latest gateway refresh succeeded, otherwise `0`. |
| `azure_appgw_last_success_timestamp_seconds` | `gateway`, `resource_group`, `subscription_id` | Unix timestamp of the last successful gateway refresh. |

Before the first successful refresh, backend health and last-success metrics are absent. After a failed refresh, the exporter retains the last successful data: backend health metrics remain available until the cache TTL expires, while the last-success timestamp remains available. Unrecognised backend health statuses are not emitted.

## Development

### Building

```sh
go build ./cmd/agw-health-exporter
```

### Testing

```sh
go test ./...
go test -race ./...
go vet ./...
```

## Contributing

Issues and pull requests are welcome. Please run the tests before submitting changes.

## License

This project is licensed under the [MIT License](LICENSE).