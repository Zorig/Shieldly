package observability

import (
	"net/http"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

type Metrics struct {
	RequestsTotal       *prometheus.CounterVec
	RequestDuration     *prometheus.HistogramVec
	ErrorsTotal         *prometheus.CounterVec
	TenantRequests      *prometheus.CounterVec
	Inflight            prometheus.Gauge
	JobsTotal           *prometheus.CounterVec
	QueueDepth          prometheus.Gauge
	APIKeyEvents        *prometheus.CounterVec
	RateLimitTotal      *prometheus.CounterVec
	APIKeyExpiring      prometheus.Gauge
	TenantQuotaExceeded *prometheus.CounterVec
	TenantFiles24h      *prometheus.GaugeVec
	TenantBytes24h      *prometheus.GaugeVec
	TenantMaxFiles      *prometheus.GaugeVec
	TenantMaxBytes      *prometheus.GaugeVec
	registry            prometheus.Registerer
	gatherer            prometheus.Gatherer
}

func NewMetrics(registry prometheus.Registerer, gatherer prometheus.Gatherer) *Metrics {
	requestsTotal := prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "shieldly_http_requests_total",
		Help: "Total HTTP requests",
	}, []string{"method", "route", "status"})

	requestDuration := prometheus.NewHistogramVec(prometheus.HistogramOpts{
		Name:    "shieldly_http_request_duration_seconds",
		Help:    "HTTP request duration in seconds",
		Buckets: []float64{0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5, 10},
	}, []string{"method", "route"})

	tenantRequests := prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "shieldly_tenant_requests_total",
		Help: "Total HTTP requests by tenant",
	}, []string{"tenant_id", "route", "status"})

	errorsTotal := prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "shieldly_http_errors_total",
		Help: "Total HTTP error responses",
	}, []string{"method", "route", "class"})

	inflight := prometheus.NewGauge(prometheus.GaugeOpts{
		Name: "shieldly_http_inflight",
		Help: "In-flight HTTP requests",
	})

	queueDepth := prometheus.NewGauge(prometheus.GaugeOpts{
		Name: "shieldly_worker_queue_depth",
		Help: "Worker job queue depth",
	})

	jobsTotal := prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "shieldly_scan_jobs_total",
		Help: "Total scan jobs processed",
	}, []string{"status"})

	apiKeyEvents := prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "shieldly_api_key_events_total",
		Help: "Total API key lifecycle events",
	}, []string{"event"})

	rateLimitTotal := prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "shieldly_rate_limit_total",
		Help: "Rate limit decisions",
	}, []string{"decision"})

	apiKeyExpiring := prometheus.NewGauge(prometheus.GaugeOpts{
		Name: "shieldly_api_key_expiring",
		Help: "API keys expiring within alert window",
	})

	tenantQuotaExceeded := prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "shieldly_tenant_quota_exceeded_total",
		Help: "Total tenant quota violations",
	}, []string{"tenant_id", "type"})

	tenantFiles24h := prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Name: "shieldly_tenant_files_24h",
		Help: "Files ingested in last 24h per tenant",
	}, []string{"tenant_id"})

	tenantBytes24h := prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Name: "shieldly_tenant_bytes_24h",
		Help: "Bytes ingested in last 24h per tenant",
	}, []string{"tenant_id"})

	tenantMaxFiles := prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Name: "shieldly_tenant_max_files_per_day",
		Help: "Configured file quota per tenant",
	}, []string{"tenant_id"})

	tenantMaxBytes := prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Name: "shieldly_tenant_max_bytes_per_day",
		Help: "Configured byte quota per tenant",
	}, []string{"tenant_id"})

	registry.MustRegister(requestsTotal, requestDuration, errorsTotal, inflight, tenantRequests, jobsTotal, queueDepth, apiKeyEvents, rateLimitTotal, apiKeyExpiring, tenantQuotaExceeded, tenantFiles24h, tenantBytes24h, tenantMaxFiles, tenantMaxBytes)

	return &Metrics{
		RequestsTotal:       requestsTotal,
		RequestDuration:     requestDuration,
		ErrorsTotal:         errorsTotal,
		TenantRequests:      tenantRequests,
		Inflight:            inflight,
		JobsTotal:           jobsTotal,
		QueueDepth:          queueDepth,
		APIKeyEvents:        apiKeyEvents,
		RateLimitTotal:      rateLimitTotal,
		APIKeyExpiring:      apiKeyExpiring,
		TenantQuotaExceeded: tenantQuotaExceeded,
		TenantFiles24h:      tenantFiles24h,
		TenantBytes24h:      tenantBytes24h,
		TenantMaxFiles:      tenantMaxFiles,
		TenantMaxBytes:      tenantMaxBytes,
		registry:            registry,
		gatherer:            gatherer,
	}
}

func (m *Metrics) Handler() http.Handler {
	return promhttp.HandlerFor(m.gatherer, promhttp.HandlerOpts{})
}

func (m *Metrics) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if m == nil {
			next.ServeHTTP(w, r)
			return
		}
		m.Inflight.Inc()
		defer m.Inflight.Dec()

		recorder := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		start := time.Now()
		next.ServeHTTP(recorder, r)
		elapsed := time.Since(start).Seconds()

		route := routeLabel(r)
		status := http.StatusText(recorder.status)
		if status == "" {
			status = "unknown"
		}

		m.RequestsTotal.WithLabelValues(r.Method, route, status).Inc()
		m.RequestDuration.WithLabelValues(r.Method, route).Observe(elapsed)
		if recorder.status >= 400 {
			m.ErrorsTotal.WithLabelValues(r.Method, route, statusClass(recorder.status)).Inc()
		}
		if tenantID, ok := TenantIDFromContext(r.Context()); ok {
			m.TenantRequests.WithLabelValues(tenantID, route, status).Inc()
		}
	})
}

func (m *Metrics) RecordJob(status string) {
	if m == nil {
		return
	}
	m.JobsTotal.WithLabelValues(status).Inc()
}

func (m *Metrics) SetQueueDepth(depth int) {
	if m == nil {
		return
	}
	m.QueueDepth.Set(float64(depth))
}

func (m *Metrics) RecordAPIKeyEvent(event string) {
	if m == nil {
		return
	}
	m.APIKeyEvents.WithLabelValues(event).Inc()
}

func (m *Metrics) RecordRateLimit(decision string) {
	if m == nil {
		return
	}
	m.RateLimitTotal.WithLabelValues(decision).Inc()
}

func (m *Metrics) SetAPIKeyExpiring(count int) {
	if m == nil {
		return
	}
	m.APIKeyExpiring.Set(float64(count))
}

func (m *Metrics) RecordTenantQuotaExceeded(tenantID, quotaType string) {
	if m == nil {
		return
	}
	m.TenantQuotaExceeded.WithLabelValues(tenantID, quotaType).Inc()
}

func (m *Metrics) SetTenantQuotaUsage(tenantID string, filesCount, bytesCount int64, maxFiles *int32, maxBytes *int64) {
	if m == nil {
		return
	}
	m.TenantFiles24h.WithLabelValues(tenantID).Set(float64(filesCount))
	m.TenantBytes24h.WithLabelValues(tenantID).Set(float64(bytesCount))
	if maxFiles != nil {
		m.TenantMaxFiles.WithLabelValues(tenantID).Set(float64(*maxFiles))
	}
	if maxBytes != nil {
		m.TenantMaxBytes.WithLabelValues(tenantID).Set(float64(*maxBytes))
	}
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (s *statusRecorder) WriteHeader(code int) {
	s.status = code
	s.ResponseWriter.WriteHeader(code)
}

func routeLabel(r *http.Request) string {
	if r.Pattern != "" {
		return r.Pattern
	}
	return r.URL.Path
}

func statusClass(status int) string {
	if status >= 500 {
		return "5xx"
	}
	return "4xx"
}
