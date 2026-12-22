package telemetry

import (
	"context"
	"net/http"
	"strconv"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

// Method limita la cardinalità: il metodo è scelto dal client.
func Method(method string) string {
	switch method {
	case "GET", "HEAD", "POST", "PUT", "PATCH", "DELETE", "OPTIONS", "CONNECT", "TRACE":
		return method
	default:
		return "_OTHER"
	}
}

// Request riceve il modello del ServeMux, mai l'URL.
func Request(ctx context.Context, method, route string) (context.Context, func(int, time.Duration)) {
	r := current(ctx)
	if r == nil {
		return ctx, func(int, time.Duration) {}
	}
	var span trace.Span
	if r.tracer != nil {
		ctx, span = r.tracer.Start(ctx, method+" "+route, trace.WithSpanKind(trace.SpanKindServer),
			trace.WithAttributes(attribute.String("http.request.method", method), attribute.String("http.route", route)))
	}
	return ctx, func(code int, duration time.Duration) {
		if span != nil {
			span.SetAttributes(attribute.Int("http.response.status_code", code))
			if code >= 500 {
				span.SetStatus(codes.Error, "")
			}
			span.End()
		}
		if m := r.metrics; m != nil {
			class := strconv.Itoa(code/100) + "xx"
			m.requests.WithLabelValues(method, route, class).Inc()
			m.duration.WithLabelValues(method, route, class).Observe(duration.Seconds())
		}
	}
}

// Provider non propaga dati ai fornitori. Il nome identifica il connettore,
// mai il server, il destinatario o l'operazione richiesti dalla persona.
func Provider(ctx context.Context, name string) (context.Context, func(bool)) {
	r := current(ctx)
	if r == nil || r.tracer == nil {
		return ctx, func(bool) {}
	}
	ctx, span := r.tracer.Start(ctx, name, trace.WithSpanKind(trace.SpanKindClient))
	return ctx, func(failed bool) {
		if failed {
			span.SetStatus(codes.Error, "")
		}
		span.End()
	}
}

type transport struct {
	name string
	base http.RoundTripper
}

// Instrument avvolge un client prima che venga condiviso, mantenendo le
// politiche di rete, le verifiche TLS e il proxy configurati dal connettore.
func Instrument(client *http.Client, name string) {
	base := client.Transport
	if base == nil {
		base = http.DefaultTransport
	}
	client.Transport = transport{name, base}
}

// RoundTrip esegue la richiesta tracciandola come chiamata a un fornitore esterno; segna errore se la chiamata fallisce o la risposta ha stato 400 o più. Senza tracce attive passa dritto al trasporto.
func (t transport) RoundTrip(req *http.Request) (*http.Response, error) {
	if r := current(req.Context()); r == nil || r.tracer == nil {
		return t.base.RoundTrip(req)
	}
	ctx, done := Provider(req.Context(), t.name)
	resp, err := t.base.RoundTrip(req.WithContext(ctx))
	done(err != nil || resp != nil && resp.StatusCode >= 400)
	return resp, err
}

// CloseIdleConnections inoltra la richiesta al trasporto sottostante, se la supporta.
func (t transport) CloseIdleConnections() {
	if c, ok := t.base.(interface{ CloseIdleConnections() }); ok {
		c.CloseIdleConnections()
	}
}
