//go:build windows

package winapi

import "testing"

func TestCachedToastReusesRenderedBitmap(t *testing.T) {
	v := toastView{kind: ToastInfo, title: "cache test", sub: "reuse", progress: -1}
	w1, h1, b1 := cachedRenderToast(v, 1.25, nil)
	w2, h2, b2 := cachedRenderToast(v, 1.25, nil)
	if w1 != w2 || h1 != h2 || len(b1) == 0 || len(b1) != len(b2) {
		t.Fatalf("cache returns inconsistent bitmaps: %dx%d/%d vs %dx%d/%d", w1, h1, len(b1), w2, h2, len(b2))
	}
	// Mutating one result must be visible through the other if the cache hit
	// returned the same backing slice rather than re-rendering.
	b1[0] = 0x7e
	if b2[0] != 0x7e {
		t.Fatal("cache miss re-rendered an identical toast")
	}

	// A different title must produce a different cache entry.
	v.title = "other title"
	_, _, b3 := cachedRenderToast(v, 1.25, nil)
	if len(b3) == len(b2) && len(b3) > 0 && b3[0] == b2[0] {
		// Same first byte is possible; compare the whole slice too.
		same := true
		for i := range b3 {
			if b3[i] != b2[i] {
				same = false
				break
			}
		}
		if same {
			t.Fatal("different toast content returned the cached bitmap")
		}
	}
}
