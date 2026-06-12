package sentinel233

import (
	"context"
	"sync"
	"time"
)

type Batcher struct {
	client        *Client
	batchSize     int
	flushInterval time.Duration
	onError       func(error)

	ch      chan Sample
	wg      sync.WaitGroup
	errMu   sync.Mutex
	lastErr error
}

type BatcherOption func(*Batcher)

func WithBatchSize(size int) BatcherOption {
	return func(b *Batcher) {
		if size > 0 {
			b.batchSize = size
		}
	}
}

func WithFlushInterval(interval time.Duration) BatcherOption {
	return func(b *Batcher) {
		if interval > 0 {
			b.flushInterval = interval
		}
	}
}

func WithBufferSize(size int) BatcherOption {
	return func(b *Batcher) {
		if size > 0 {
			b.ch = make(chan Sample, size)
		}
	}
}

func WithErrorHandler(onError func(error)) BatcherOption {
	return func(b *Batcher) {
		b.onError = onError
	}
}

func NewBatcher(client *Client, opts ...BatcherOption) *Batcher {
	b := &Batcher{
		client:        client,
		batchSize:     128,
		flushInterval: 5 * time.Second,
		ch:            make(chan Sample, 1024),
	}
	for _, opt := range opts {
		if opt != nil {
			opt(b)
		}
	}
	b.wg.Add(1)
	go b.loop()
	return b
}

func (b *Batcher) Add(ctx context.Context, sample Sample) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case b.ch <- sample:
		return nil
	}
}

func (b *Batcher) Close(ctx context.Context) error {
	close(b.ch)
	done := make(chan struct{})
	go func() {
		b.wg.Wait()
		close(done)
	}()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-done:
		b.errMu.Lock()
		defer b.errMu.Unlock()
		return b.lastErr
	}
}

func (b *Batcher) loop() {
	defer b.wg.Done()
	ticker := time.NewTicker(b.flushInterval)
	defer ticker.Stop()
	batch := make([]Sample, 0, b.batchSize)

	flush := func() {
		if len(batch) == 0 {
			return
		}
		_, err := b.client.WriteSamples(context.Background(), batch...)
		if err != nil {
			b.recordError(err)
		}
		batch = batch[:0]
	}

	for {
		select {
		case sample, ok := <-b.ch:
			if !ok {
				flush()
				return
			}
			batch = append(batch, sample)
			if len(batch) >= b.batchSize {
				flush()
			}
		case <-ticker.C:
			flush()
		}
	}
}

func (b *Batcher) recordError(err error) {
	b.errMu.Lock()
	b.lastErr = err
	b.errMu.Unlock()
	if b.onError != nil {
		b.onError(err)
	}
}
