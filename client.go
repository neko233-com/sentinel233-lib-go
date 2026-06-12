package sentinel233

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const (
	NativeWritePath  = "/api/sentinel/v1/write"
	DefaultUserAgent = "sentinel233-lib-go/0.1"
)

type MetricType string

const (
	MetricTypeCounter   MetricType = "counter"
	MetricTypeGauge     MetricType = "gauge"
	MetricTypeHistogram MetricType = "histogram"
	MetricTypeSummary   MetricType = "summary"
	MetricTypeRuntime   MetricType = "runtime"
)

type Client struct {
	endpoint      string
	httpClient    *http.Client
	userAgent     string
	headers       map[string]string
	resource      map[string]string
	defaultLabels map[string]string
}

type Option func(*Client)

func WithHTTPClient(httpClient *http.Client) Option {
	return func(c *Client) {
		if httpClient != nil {
			c.httpClient = httpClient
		}
	}
}

func WithHeader(name, value string) Option {
	return func(c *Client) {
		if name != "" {
			c.headers[name] = value
		}
	}
}

func WithUserAgent(userAgent string) Option {
	return func(c *Client) {
		if userAgent != "" {
			c.userAgent = userAgent
		}
	}
}

func WithResource(labels map[string]string) Option {
	return func(c *Client) {
		mergeStringMap(c.resource, labels)
	}
}

func WithResourceLabel(name, value string) Option {
	return func(c *Client) {
		if name != "" {
			c.resource[name] = value
		}
	}
}

func WithDefaultLabels(labels map[string]string) Option {
	return func(c *Client) {
		mergeStringMap(c.defaultLabels, labels)
	}
}

func New(serverOrWriteURL string, opts ...Option) (*Client, error) {
	endpoint, err := normalizeEndpoint(serverOrWriteURL)
	if err != nil {
		return nil, err
	}
	client := &Client{
		endpoint: endpoint,
		httpClient: &http.Client{
			Timeout: 10 * time.Second,
		},
		userAgent:     DefaultUserAgent,
		headers:       make(map[string]string),
		resource:      make(map[string]string),
		defaultLabels: make(map[string]string),
	}
	for _, opt := range opts {
		if opt != nil {
			opt(client)
		}
	}
	return client, nil
}

func (c *Client) Endpoint() string {
	return c.endpoint
}

type WriteRequest struct {
	Resource map[string]string `json:"resource,omitempty"`
	Samples  []Sample          `json:"samples,omitempty"`
	Metrics  []Metric          `json:"metrics,omitempty"`
}

type Metric struct {
	Name        string            `json:"name"`
	Description string            `json:"description,omitempty"`
	Unit        string            `json:"unit,omitempty"`
	Type        MetricType        `json:"type,omitempty"`
	Labels      map[string]string `json:"labels,omitempty"`
	Samples     []Sample          `json:"samples,omitempty"`
}

type Sample struct {
	Name      string
	Timestamp time.Time
	Value     float64
	Labels    map[string]string
}

type WriteResponse struct {
	Written int `json:"written"`
}

func (c *Client) Write(ctx context.Context, req WriteRequest) (WriteResponse, error) {
	if c == nil {
		return WriteResponse{}, errors.New("sentinel233: nil client")
	}
	payload, err := c.nativePayload(req)
	if err != nil {
		return WriteResponse{}, err
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return WriteResponse{}, fmt.Errorf("sentinel233: marshal native payload: %w", err)
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint, bytes.NewReader(body))
	if err != nil {
		return WriteResponse{}, fmt.Errorf("sentinel233: create request: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Accept", "application/json")
	httpReq.Header.Set("User-Agent", c.userAgent)
	for name, value := range c.headers {
		httpReq.Header.Set(name, value)
	}

	resp, err := c.httpClient.Do(httpReq)
	if err != nil {
		return WriteResponse{}, fmt.Errorf("sentinel233: write native samples: %w", err)
	}
	defer resp.Body.Close()

	respBody, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return WriteResponse{}, fmt.Errorf("sentinel233: write failed: status=%d body=%s", resp.StatusCode, strings.TrimSpace(string(respBody)))
	}

	var envelope struct {
		Status string        `json:"status"`
		Data   WriteResponse `json:"data"`
		Error  string        `json:"error"`
	}
	if len(respBody) == 0 {
		return WriteResponse{}, nil
	}
	if err := json.Unmarshal(respBody, &envelope); err != nil {
		return WriteResponse{}, fmt.Errorf("sentinel233: decode response: %w", err)
	}
	if envelope.Status == "error" {
		return WriteResponse{}, fmt.Errorf("sentinel233: write failed: %s", envelope.Error)
	}
	return envelope.Data, nil
}

func (c *Client) WriteSamples(ctx context.Context, samples ...Sample) (WriteResponse, error) {
	return c.Write(ctx, WriteRequest{Samples: samples})
}

func (c *Client) WriteMetrics(ctx context.Context, metrics ...Metric) (WriteResponse, error) {
	return c.Write(ctx, WriteRequest{Metrics: metrics})
}

func (c *Client) nativePayload(req WriteRequest) (nativeWriteRequest, error) {
	if len(req.Samples) == 0 && len(req.Metrics) == 0 {
		return nativeWriteRequest{}, errors.New("sentinel233: write request has no samples or metrics")
	}
	payload := nativeWriteRequest{
		Resource: mergeMaps(c.resource, req.Resource),
	}
	for _, sample := range req.Samples {
		if strings.TrimSpace(sample.Name) == "" {
			return nativeWriteRequest{}, errors.New("sentinel233: sample name is required")
		}
		payload.Samples = append(payload.Samples, nativeSample{
			Name:      sample.Name,
			Timestamp: unixMilliOrZero(sample.Timestamp),
			Value:     sample.Value,
			Labels:    mergeMaps(c.defaultLabels, sample.Labels),
		})
	}
	for _, metric := range req.Metrics {
		if strings.TrimSpace(metric.Name) == "" {
			return nativeWriteRequest{}, errors.New("sentinel233: metric name is required")
		}
		nativeMetric := nativeMetric{
			Name:        metric.Name,
			Description: metric.Description,
			Unit:        metric.Unit,
			Type:        string(metric.Type),
			Labels:      mergeMaps(c.defaultLabels, metric.Labels),
		}
		for _, sample := range metric.Samples {
			nativeMetric.Samples = append(nativeMetric.Samples, nativeSample{
				Name:      sample.Name,
				Timestamp: unixMilliOrZero(sample.Timestamp),
				Value:     sample.Value,
				Labels:    cloneStringMap(sample.Labels),
			})
		}
		payload.Metrics = append(payload.Metrics, nativeMetric)
	}
	return payload, nil
}

type nativeWriteRequest struct {
	Resource map[string]string `json:"resource,omitempty"`
	Samples  []nativeSample    `json:"samples,omitempty"`
	Metrics  []nativeMetric    `json:"metrics,omitempty"`
}

type nativeMetric struct {
	Name        string            `json:"name"`
	Description string            `json:"description,omitempty"`
	Unit        string            `json:"unit,omitempty"`
	Type        string            `json:"type,omitempty"`
	Labels      map[string]string `json:"labels,omitempty"`
	Samples     []nativeSample    `json:"samples,omitempty"`
}

type nativeSample struct {
	Name      string            `json:"name,omitempty"`
	Timestamp int64             `json:"timestamp,omitempty"`
	Value     float64           `json:"value"`
	Labels    map[string]string `json:"labels,omitempty"`
}

func normalizeEndpoint(raw string) (string, error) {
	if strings.TrimSpace(raw) == "" {
		return "", errors.New("sentinel233: server URL is required")
	}
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return "", fmt.Errorf("sentinel233: parse server URL: %w", err)
	}
	if parsed.Scheme == "" || parsed.Host == "" {
		return "", fmt.Errorf("sentinel233: server URL must include scheme and host")
	}
	if !strings.HasSuffix(strings.TrimRight(parsed.Path, "/"), NativeWritePath) {
		parsed.Path = strings.TrimRight(parsed.Path, "/") + NativeWritePath
	}
	return parsed.String(), nil
}

func unixMilliOrZero(ts time.Time) int64 {
	if ts.IsZero() {
		return 0
	}
	return ts.UnixNano() / int64(time.Millisecond)
}

func cloneStringMap(src map[string]string) map[string]string {
	if len(src) == 0 {
		return nil
	}
	dst := make(map[string]string, len(src))
	mergeStringMap(dst, src)
	return dst
}

func mergeMaps(base, override map[string]string) map[string]string {
	if len(base) == 0 && len(override) == 0 {
		return nil
	}
	dst := make(map[string]string, len(base)+len(override))
	mergeStringMap(dst, base)
	mergeStringMap(dst, override)
	return dst
}

func mergeStringMap(dst, src map[string]string) {
	for name, value := range src {
		if name != "" {
			dst[name] = value
		}
	}
}
