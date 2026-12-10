# Layered metrics sidecar (USE host + containers + middleware).
# Rendered by run.sh. Secrets only via env / .env — never commit.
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
      processes: {}
      process:
        mute_process_name_error: true
        mute_process_exe_error: true
        mute_process_io_error: true
        mute_process_user_error: true

  docker_stats:
    endpoint: unix:///var/run/docker.sock
    # Host Docker Engine 25+/29 rejects default client 1.25 — pin explicitly.
    api_version: "1.44"
    collection_interval: 30s
    timeout: 20s

  redis/biz:
    endpoint: "${REDIS_ENDPOINT}"
    password: "${REDIS_PASSWORD}"
    collection_interval: 30s

  mysql/biz:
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
  memory_limiter:
    check_interval: 5s
    limit_mib: 512
    spike_limit_mib: 128

  resourcedetection:
    detectors: [env, system]
    system:
      hostname_sources: [os]

  batch:
    send_batch_size: 512
    timeout: 5s

  resource/host:
    attributes:
      - key: deployment.environment
        value: production
        action: upsert
      - key: service.namespace
        value: dtok-infra
        action: upsert
      - key: service.name
        value: hostmetrics
        action: upsert
      - key: telemetry.signal.layer
        value: host-use
        action: upsert

  resource/docker:
    attributes:
      - key: deployment.environment
        value: production
        action: upsert
      - key: service.namespace
        value: dtok-infra
        action: upsert
      - key: service.name
        value: docker-stats
        action: upsert
      - key: telemetry.signal.layer
        value: container
        action: upsert

  resource/redis_biz:
    attributes:
      - key: deployment.environment
        value: production
        action: upsert
      - key: service.namespace
        value: dtok
        action: upsert
      - key: service.name
        value: redis-dtok
        action: upsert
      - key: db.system
        value: redis
        action: upsert
      - key: telemetry.signal.layer
        value: middleware
        action: upsert

  resource/mysql_biz:
    attributes:
      - key: deployment.environment
        value: production
        action: upsert
      - key: service.namespace
        value: dtok
        action: upsert
      - key: service.name
        value: mysql-dtok
        action: upsert
      - key: db.system
        value: mysql
        action: upsert
      - key: telemetry.signal.layer
        value: middleware
        action: upsert

  resource/nginx:
    attributes:
      - key: deployment.environment
        value: production
        action: upsert
      - key: service.namespace
        value: dtok-infra
        action: upsert
      - key: service.name
        value: nginx-edge
        action: upsert
      - key: telemetry.signal.layer
        value: middleware
        action: upsert

  resource/redis_om:
    attributes:
      - key: deployment.environment
        value: production
        action: upsert
      - key: service.namespace
        value: openmontage
        action: upsert
      - key: service.name
        value: redis-om
        action: upsert
      - key: db.system
        value: redis
        action: upsert
      - key: telemetry.signal.layer
        value: middleware
        action: upsert

  resource/pg_om:
    attributes:
      - key: deployment.environment
        value: production
        action: upsert
      - key: service.namespace
        value: openmontage
        action: upsert
      - key: service.name
        value: postgres-om
        action: upsert
      - key: db.system
        value: postgresql
        action: upsert
      - key: telemetry.signal.layer
        value: middleware
        action: upsert

exporters:
  otlp:
    endpoint: "${COLLECTOR_ENDPOINT}"
    tls:
      insecure: true

service:
  pipelines:
    metrics/host:
      receivers: [hostmetrics]
      processors: [memory_limiter, resourcedetection, resource/host, batch]
      exporters: [otlp]
    metrics/docker:
      receivers: [docker_stats]
      processors: [memory_limiter, resourcedetection, resource/docker, batch]
      exporters: [otlp]
    metrics/redis_biz:
      receivers: [redis/biz]
      processors: [memory_limiter, resourcedetection, resource/redis_biz, batch]
      exporters: [otlp]
    metrics/mysql_biz:
      receivers: [mysql/biz]
      processors: [memory_limiter, resourcedetection, resource/mysql_biz, batch]
      exporters: [otlp]
    metrics/nginx:
      receivers: [nginx]
      processors: [memory_limiter, resourcedetection, resource/nginx, batch]
      exporters: [otlp]
__OM_PIPELINES__
