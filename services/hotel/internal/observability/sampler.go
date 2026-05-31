package observability

import (
	"strings"

	sdktrace "go.opentelemetry.io/otel/sdk/trace"
)

type PriorityRouteSampler struct {
	priorityPrefix string
	fallback       sdktrace.Sampler
}

func NewPriorityRouteSampler(prefix string, fallback sdktrace.Sampler) sdktrace.Sampler {
	return &PriorityRouteSampler{priorityPrefix: prefix, fallback: fallback}
}

func (s *PriorityRouteSampler) ShouldSample(p sdktrace.SamplingParameters) sdktrace.SamplingResult {
	for _, attr := range p.Attributes {
		if string(attr.Key) != "http.route" {
			continue
		}
		if route, ok := attr.Value.AsInterface().(string); ok && strings.HasPrefix(route, s.priorityPrefix) {
			return sdktrace.SamplingResult{Decision: sdktrace.RecordAndSample}
		}
	}
	return s.fallback.ShouldSample(p)
}

func (s *PriorityRouteSampler) Description() string {
	return "PriorityRouteSampler{" + s.priorityPrefix + "}"
}
