package jobs

import "testing"

func TestManagerCloseIsIdempotent(t *testing.T) {
	m := New(Deps{TmpDir: t.TempDir()})
	m.Close()
	m.Close()
}
