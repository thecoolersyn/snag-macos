//go:build windows

package winapi

import (
	"sync"
	"testing"
)

// Concurrent cues must not alias or mutate each other's PCM buffers.
func TestPlayWavConcurrentCues(t *testing.T) {
	data := make([]byte, 128)
	var wg sync.WaitGroup
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			PlayWav(data)
		}()
	}
	wg.Wait()
}
