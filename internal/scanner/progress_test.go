package scanner

import (
	"fmt"
	"sync"
	"testing"
)

func TestScanProgressConcurrentAccess(t *testing.T) {
	p := &ScanProgress{}
	const numTasks = 20

	var wg sync.WaitGroup
	// Writer goroutines adding and completing tasks concurrently
	for i := range numTasks {
		p.AddTask(i, fmt.Sprintf("task-%d", i))
	}

	for i := range numTasks {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			p.CompleteTask(id)
		}(i)
	}

	// Reader goroutine taking snapshots concurrently (simulating UI spinner ticks)
	wg.Add(1)
	go func() {
		defer wg.Done()
		for range 50 {
			for _, task := range p.Snapshot() {
				if task.Completed && task.Duration() < 0 {
					t.Errorf("task %v has negative duration: %v", task.Id, task.Duration())
				}
			}
		}
	}()

	wg.Wait()

	snap := p.Snapshot()
	if len(snap) != numTasks {
		t.Fatalf("expected %d tasks, got %d", numTasks, len(snap))
	}
	for _, task := range snap {
		if !task.Completed {
			t.Fatalf("expected task %v to be completed", task.Id)
		}
		if task.Duration() < 0 {
			t.Fatalf("expected non-negative duration for task %v, got %v", task.Id, task.Duration())
		}
	}
}
