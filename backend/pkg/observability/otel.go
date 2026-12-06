package observability

import (
	"context"
	"log"
	"os"
	"strconv"
	"strings"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/exporters/otlp/otlplog/otlploggrpc"
	"go.opentelemetry.io/otel/exporters/otlp/otlpmetric/otlpmetricgrpc"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracegrpc"
	"go.opentelemetry.io/otel/log/global"
	"go.opentelemetry.io/otel/propagation"
	sdklog "go.opentelemetry.io/otel/sdk/log"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	semconv "go.opentelemetry.io/otel/semconv/v1.24.0"
)

// Init configures OpenTelemetry OTLP exporters when OTEL_EXPORTER_OTLP_ENDPOINT is set.
// No-op when the endpoint is empty (local/dev without SigNoz).
func Init(component string) (flush func(), err error) {
	endpoint := strings.TrimSpace(os.Getenv("OTEL_EXPORTER_OTLP_ENDPOINT"))
	if endpoint == "" {
		return func() {}, nil
	}

	ctx := context.Background()
	serviceName := strings.TrimSpace(os.Getenv("OTEL_SERVICE_NAME"))
	if serviceName == "" {
		serviceName = "ai-panel-gateway"
	}
	env := strings.TrimSpace(os.Getenv("OTEL_DEPLOYMENT_ENVIRONMENT"))
	if env == "" {
		env = strings.TrimSpace(os.Getenv("SENTRY_ENVIRONMENT"))
	}
	if env == "" {
		env = "production"
	}

	res, err := resource.Merge(
		resource.Default(),
		resource.NewWithAttributes(
			semconv.SchemaURL,
			semconv.ServiceName(serviceName),
			semconv.ServiceNamespace("ai-panel"),
			semconv.DeploymentEnvironment(env),
			semconv.ServiceInstanceID(component),
		),
	)
	if err != nil {
		return func() {}, err
	}

	traceExp, err := otlptracegrpc.New(ctx)
	if err != nil {
		return func() {}, err
	}
	metricExp, err := otlpmetricgrpc.New(ctx)
	if err != nil {
		_ = traceExp.Shutdown(ctx)
		return func() {}, err
	}
	logExp, err := otlploggrpc.New(ctx)
	if err != nil {
		_ = traceExp.Shutdown(ctx)
		_ = metricExp.Shutdown(ctx)
		return func() {}, err
	}

	sampler := sdktrace.ParentBased(sdktrace.TraceIDRatioBased(sampleRate(0.15)))
	tp := sdktrace.NewTracerProvider(
		sdktrace.WithBatcher(traceExp),
		sdktrace.WithResource(res),
		sdktrace.WithSampler(sampler),
	)
	mp := sdkmetric.NewMeterProvider(
		sdkmetric.WithReader(sdkmetric.NewPeriodicReader(metricExp)),
		sdkmetric.WithResource(res),
	)
	lp := sdklog.NewLoggerProvider(
		sdklog.WithProcessor(sdklog.NewBatchProcessor(logExp)),
		sdklog.WithResource(res),
	)

	otel.SetTracerProvider(tp)
	otel.SetMeterProvider(mp)
	global.SetLoggerProvider(lp)
	otel.SetTextMapPropagator(propagation.NewCompositeTextMapPropagator(
		propagation.TraceContext{},
		propagation.Baggage{},
	))

	log.Printf("observability: otel enabled (service=%s component=%s env=%s endpoint=%s)", serviceName, component, env, endpoint)

	return func() {
		c, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = tp.Shutdown(c)
		_ = mp.Shutdown(c)
		_ = lp.Shutdown(c)
	}, nil
}

func sampleRate(def float64) float64 {
	v := strings.TrimSpace(os.Getenv("OTEL_TRACES_SAMPLER_ARG"))
	if v == "" {
		v = strings.TrimSpace(os.Getenv("SENTRY_TRACES_SAMPLE_RATE"))
	}
	if v == "" {
		return def
	}
	parsed, err := strconv.ParseFloat(v, 64)
	if err != nil || parsed < 0 || parsed > 1 {
		return def
	}
	return parsed
}

// PublicConfigJSON returns browser-safe observability settings (no Sentry).
func PublicConfigJSON() map[string]any {
	return map[string]any{
		"otelEnabled": true,
		"environment": firstNonEmpty(
			os.Getenv("OTEL_DEPLOYMENT_ENVIRONMENT"),
			os.Getenv("SENTRY_ENVIRONMENT"),
			"production",
		),
		"release": strings.TrimSpace(os.Getenv("OTEL_RESOURCE_ATTRIBUTES")),
	}
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if s := strings.TrimSpace(v); s != "" {
			return s
		}
	}
	return ""
}
