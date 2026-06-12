# sentinel233-lib-go

Native Go client for Sentinel233 Server.

This package writes structured runtime and application samples to Sentinel233 Server through:

```text
POST /api/sentinel/v1/write
```

Prometheus `/metrics` remains supported by Sentinel233 Server, but this client is the first-party native path for lower-latency structured telemetry.

## Install

```bash
go get github.com/neko233-com/sentinel233-lib-go
```

## Basic write

```go
package main

import (
	"context"
	"log"

	sentinel233 "github.com/neko233-com/sentinel233-lib-go"
)

func main() {
	client, err := sentinel233.New(
		"http://localhost:23390",
		sentinel233.WithResourceLabel("service.name", "checkout-api"),
		sentinel233.WithDefaultLabels(map[string]string{"env": "prod"}),
	)
	if err != nil {
		log.Fatal(err)
	}

	_, err = client.WriteSamples(context.Background(), sentinel233.Sample{
		Name:   "checkout_orders_total",
		Value:  1,
		Labels: map[string]string{"status": "ok"},
	})
	if err != nil {
		log.Fatal(err)
	}
}
```

## Runtime metrics

```go
_, err := client.WriteRuntime(context.Background(), map[string]string{
	"runtime": "go",
})
```

To run a periodic runtime reporter:

```go
ctx, cancel := context.WithCancel(context.Background())
defer cancel()

sentinel233.StartRuntimeReporter(ctx, client, 15*time.Second, nil, func(err error) {
	log.Printf("sentinel233 runtime write failed: %v", err)
})
```

## Async batching

```go
batcher := sentinel233.NewBatcher(client, sentinel233.WithBatchSize(256))
defer batcher.Close(context.Background())

_ = batcher.Add(context.Background(), sentinel233.Sample{
	Name:  "match_tick_duration_seconds",
	Value: 0.016,
})
```

## Automation

```bash
make test
scripts/release.sh v0.1.0
```

On Windows:

```powershell
.\scripts\test.ps1
.\scripts\release.ps1 v0.1.0
```
