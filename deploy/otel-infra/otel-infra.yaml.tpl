# Rendered by run.sh via envsubst. Do not put secrets in git.
receivers:
  hostmetrics:
    collection_interval: 30s
    root_path: /hostfs
    scrapers:
      cpu:
        metrics:
          system.cpu.utilization:
            enabled: true
      memory:
        metrics:
          system.memory.utilization:
            enabled: true
      disk: {}
      filesystem:
        metrics:
          system.filesystem.utilization:
            enabled: true
      load: {}
      network: {}
      paging: {}

  redis:
    endpoint: "${REDIS_ENDPOINT}"
    password: "${REDIS_PASSWORD}"
    collection_interval: 30s

  mysql:
    endpoint: "${MYSQL_ENDPOINT}"
    username: "${MYSQL_USERNAME}"
    password: "${MYSQL_PASSWORD}"
    database: "${MYSQL_DATABASE}"
    collection_interval: 30s

  nginx:
    endpoint: "${NGINX_STUB_STATUS_URL}"
    collection_interval: 30s
__OM_RECEIVERS__

processors:
  resourcedetection:
    detectors: [env, system]
    system:
      hostname_sources: [os]
  batch:
    send_batch_size: 512
    timeout: 5s
  attributes/infra:
    actions:
      - key: deployment.environment
        value: production
        action: upsert
      - key: service.namespace
        value: dtok-infra
        action: upsert

exporters:
  otlp:
    endpoint: "${COLLECTOR_ENDPOINT}"
    tls:
      insecure: true

service:
  pipelines:
    metrics:
      receivers: [hostmetrics, redis, mysql, nginx__OM_RECEIVER_NAMES__]
      processors: [resourcedetection, attributes/infra, batch]
      exporters: [otlp]
