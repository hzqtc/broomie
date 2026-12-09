package scanner

import (
	"sync"
	"time"
)

type ScanProgress struct {
	mu    sync.RWMutex
	tasks []*ScanTask
}

type ScanTask struct {
	Id          any
	Description string
	Completed   bool
	StartTime   time.Time
	FinishTime  time.Time
}

func (t ScanTask) Duration() time.Duration {
	if t.Completed {
		return t.FinishTime.Sub(t.StartTime)
	}
	return time.Since(t.StartTime)
}

func (p *ScanProgress) Reset() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.tasks = nil
}

func (p *ScanProgress) AddTask(taskId any, desc string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.tasks = append(p.tasks, &ScanTask{
		Id:          taskId,
		Description: desc,
		Completed:   false,
		StartTime:   time.Now(),
	})
}

func (p *ScanProgress) CompleteTask(taskId any) {
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, t := range p.tasks {
		if t.Id == taskId {
			t.FinishTime = time.Now()
			t.Completed = true
			break
		}
	}
}

// Snapshot returns a race-free copy of all tracked tasks.
func (p *ScanProgress) Snapshot() []ScanTask {
	p.mu.RLock()
	defer p.mu.RUnlock()
	out := make([]ScanTask, len(p.tasks))
	for i, t := range p.tasks {
		out[i] = *t
	}
	return out
}
