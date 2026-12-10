package platform

import (
	"os"
	"sync"
)

// Tracked external child processes (e.g. sing-box spawned by the deep
// checker). The registry lets the backend force-kill any child it started
// even when the owning goroutine leaked or the process was orphaned, so a
// backend shutdown does not leave orphaned sing-box instances running.
var (
	procMu   sync.Mutex
	procPids = map[int]bool{}
)

// TrackProcess records a spawned child PID so it can be force-killed on
// shutdown. Safe to call concurrently from many workers.
func TrackProcess(pid int) {
	if pid <= 0 {
		return
	}
	procMu.Lock()
	procPids[pid] = true
	procMu.Unlock()
}

// UntrackProcess removes a PID that has been cleaned up normally.
func UntrackProcess(pid int) {
	if pid <= 0 {
		return
	}
	procMu.Lock()
	delete(procPids, pid)
	procMu.Unlock()
}

// KillTrackedProcesses terminates every still-tracked child and returns how
// many PIDs it attempted. Errors (already-exited PIDs) are ignored.
func KillTrackedProcesses() int {
	procMu.Lock()
	pids := make([]int, 0, len(procPids))
	for pid := range procPids {
		pids = append(pids, pid)
		delete(procPids, pid)
	}
	procMu.Unlock()

	killed := 0
	for _, pid := range pids {
		p, err := os.FindProcess(pid)
		if err != nil {
			continue
		}
		if err := p.Kill(); err == nil {
			killed++
		}
	}
	return killed
}
