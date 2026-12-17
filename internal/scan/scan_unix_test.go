//go:build unix

package scan

import (
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

func TestScanSkipsFIFO(t *testing.T) {
	dir := t.TempDir()
	if err := syscall.Mkfifo(filepath.Join(dir, "pipe"), 0o644); err != nil {
		t.Skipf("mkfifo: %v", err)
	}
	done := make(chan Result, 1)
	go func() {
		res, _ := Scan(dir, Options{MaxDepth: 0, Search: "needle"})
		done <- res
	}()
	select {
	case res := <-done:
		if e := entry(t, res, "pipe"); e.Type != TypeOther || e.SearchHit {
			t.Fatalf("fifo entry %+v", e)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Scan blocked on a FIFO")
	}
}
