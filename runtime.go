package sentinel233

import (
	"context"
	"runtime"
	"time"
)

func RuntimeMetrics(labels map[string]string) []Metric {
	var mem runtime.MemStats
	runtime.ReadMemStats(&mem)
	return []Metric{
		runtimeGauge("sentinel_runtime_goroutines", "count", float64(runtime.NumGoroutine()), labels),
		runtimeGauge("sentinel_runtime_cgo_calls", "count", float64(runtime.NumCgoCall()), labels),
		runtimeGauge("sentinel_runtime_heap_alloc_bytes", "bytes", float64(mem.HeapAlloc), labels),
		runtimeGauge("sentinel_runtime_heap_sys_bytes", "bytes", float64(mem.HeapSys), labels),
		runtimeGauge("sentinel_runtime_heap_idle_bytes", "bytes", float64(mem.HeapIdle), labels),
		runtimeGauge("sentinel_runtime_heap_inuse_bytes", "bytes", float64(mem.HeapInuse), labels),
		runtimeGauge("sentinel_runtime_heap_released_bytes", "bytes", float64(mem.HeapReleased), labels),
		runtimeGauge("sentinel_runtime_stack_inuse_bytes", "bytes", float64(mem.StackInuse), labels),
		runtimeGauge("sentinel_runtime_gc_cycles_total", "count", float64(mem.NumGC), labels),
		runtimeGauge("sentinel_runtime_gc_pause_total_ns", "nanoseconds", float64(mem.PauseTotalNs), labels),
	}
}

func (c *Client) WriteRuntime(ctx context.Context, labels map[string]string) (WriteResponse, error) {
	return c.WriteMetrics(ctx, RuntimeMetrics(labels)...)
}

func StartRuntimeReporter(ctx context.Context, client *Client, interval time.Duration, labels map[string]string, onError func(error)) {
	if interval <= 0 {
		interval = 15 * time.Second
	}
	go func() {
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				if _, err := client.WriteRuntime(ctx, labels); err != nil && onError != nil {
					onError(err)
				}
			}
		}
	}()
}

func runtimeGauge(name, unit string, value float64, labels map[string]string) Metric {
	return Metric{
		Name:   name,
		Type:   MetricTypeRuntime,
		Unit:   unit,
		Labels: cloneStringMap(labels),
		Samples: []Sample{
			{Value: value},
		},
	}
}
