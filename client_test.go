package sentinel233

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestClientWriteSamples(t *testing.T) {
	var got nativeWriteRequest
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != NativeWritePath {
			t.Fatalf("path = %s", r.URL.Path)
		}
		if r.Header.Get("X-Test") != "ok" {
			t.Fatalf("missing custom header")
		}
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
			t.Fatalf("decode request: %v", err)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"status": "success",
			"data":   map[string]any{"written": 1},
		})
	}))
	defer server.Close()

	client, err := New(server.URL,
		WithHeader("X-Test", "ok"),
		WithResourceLabel("service.name", "checkout"),
		WithDefaultLabels(map[string]string{"env": "test"}),
	)
	if err != nil {
		t.Fatalf("new client: %v", err)
	}

	ts := time.Unix(1710000000, 123000000)
	resp, err := client.WriteSamples(context.Background(), Sample{
		Name:      "sentinel_request_total",
		Timestamp: ts,
		Value:     7,
		Labels:    map[string]string{"route": "/pay"},
	})
	if err != nil {
		t.Fatalf("write samples: %v", err)
	}
	if resp.Written != 1 {
		t.Fatalf("written = %d", resp.Written)
	}
	if got.Resource["service.name"] != "checkout" {
		t.Fatalf("resource = %#v", got.Resource)
	}
	if len(got.Samples) != 1 {
		t.Fatalf("samples = %#v", got.Samples)
	}
	sample := got.Samples[0]
	if sample.Name != "sentinel_request_total" || sample.Value != 7 {
		t.Fatalf("sample = %#v", sample)
	}
	if sample.Timestamp != 1710000000123 {
		t.Fatalf("timestamp = %d", sample.Timestamp)
	}
	if sample.Labels["env"] != "test" || sample.Labels["route"] != "/pay" {
		t.Fatalf("labels = %#v", sample.Labels)
	}
}

func TestClientWriteMetrics(t *testing.T) {
	var got nativeWriteRequest
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
			t.Fatalf("decode request: %v", err)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"status": "success",
			"data":   map[string]any{"written": 2},
		})
	}))
	defer server.Close()

	client, err := New(server.URL + NativeWritePath)
	if err != nil {
		t.Fatalf("new client: %v", err)
	}
	resp, err := client.WriteMetrics(context.Background(), Metric{
		Name: "sentinel_runtime_goroutines",
		Type: MetricTypeGauge,
		Unit: "count",
		Samples: []Sample{
			{Value: 3},
			{Value: 4, Labels: map[string]string{"state": "busy"}},
		},
	})
	if err != nil {
		t.Fatalf("write metrics: %v", err)
	}
	if resp.Written != 2 {
		t.Fatalf("written = %d", resp.Written)
	}
	if len(got.Metrics) != 1 || got.Metrics[0].Name != "sentinel_runtime_goroutines" {
		t.Fatalf("metrics = %#v", got.Metrics)
	}
	if got.Metrics[0].Samples[1].Labels["state"] != "busy" {
		t.Fatalf("sample labels = %#v", got.Metrics[0].Samples[1].Labels)
	}
}

func TestClientErrorResponse(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "bad write", http.StatusBadRequest)
	}))
	defer server.Close()

	client, err := New(server.URL)
	if err != nil {
		t.Fatalf("new client: %v", err)
	}
	_, err = client.WriteSamples(context.Background(), Sample{Name: "x", Value: 1})
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestRuntimeMetrics(t *testing.T) {
	metrics := RuntimeMetrics(map[string]string{"service.name": "api"})
	if len(metrics) == 0 {
		t.Fatal("expected runtime metrics")
	}
	for _, metric := range metrics {
		if metric.Name == "" {
			t.Fatalf("metric has empty name: %#v", metric)
		}
		if metric.Type != MetricTypeRuntime {
			t.Fatalf("metric type = %q", metric.Type)
		}
		if len(metric.Samples) != 1 {
			t.Fatalf("metric samples = %#v", metric.Samples)
		}
	}
}

func TestBatcherFlushesOnClose(t *testing.T) {
	writes := make(chan nativeWriteRequest, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var got nativeWriteRequest
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
			t.Fatalf("decode request: %v", err)
		}
		writes <- got
		_ = json.NewEncoder(w).Encode(map[string]any{
			"status": "success",
			"data":   map[string]any{"written": len(got.Samples)},
		})
	}))
	defer server.Close()

	client, err := New(server.URL)
	if err != nil {
		t.Fatalf("new client: %v", err)
	}
	batcher := NewBatcher(client, WithBatchSize(10), WithFlushInterval(time.Hour))
	if err := batcher.Add(context.Background(), Sample{Name: "queued", Value: 9}); err != nil {
		t.Fatalf("add: %v", err)
	}
	if err := batcher.Close(context.Background()); err != nil {
		t.Fatalf("close: %v", err)
	}
	select {
	case got := <-writes:
		if len(got.Samples) != 1 || got.Samples[0].Name != "queued" {
			t.Fatalf("write = %#v", got)
		}
	default:
		t.Fatal("expected flushed write")
	}
}

func TestNormalizeEndpoint(t *testing.T) {
	client, err := New("http://localhost:23390")
	if err != nil {
		t.Fatalf("new client: %v", err)
	}
	if client.Endpoint() != "http://localhost:23390/api/sentinel/v1/write" {
		t.Fatalf("endpoint = %s", client.Endpoint())
	}
}
