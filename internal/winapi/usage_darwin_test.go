//go:build darwin

package winapi

import (
	"os"
	"testing"
)

func TestProcessUsageSelf(t *testing.T) {
	cpu, mem, err := ProcessUsage(os.Getpid())
	if err != nil {
		t.Fatal(err)
	}
	if cpu == 0 || mem == 0 {
		t.Fatalf("ProcessUsage = (%d, %d), want positive values", cpu, mem)
	}
}

func BenchmarkProcessUsage(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_, _, _ = ProcessUsage(os.Getpid())
	}
}
