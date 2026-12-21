package dependencycache

import (
	"context"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

func TestConcurrentLockLifecycle(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	path := filepath.Join(t.TempDir(), "resource.lock")
	var wg sync.WaitGroup
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 50; j++ {
				unlock, err := acquire(ctx, path)
				if err != nil {
					t.Errorf("acquire: %v", err)
					return
				}
				if err := unlock(); err != nil {
					t.Errorf("unlock: %v", err)
					return
				}
			}
		}()
	}
	wg.Wait()
}
