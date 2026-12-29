package applock

import (
	"sync"

	"github.com/safing/portmaster/base/database/record"
)

const statusRuntimeKey = "applock/status"

// Status is the current status of the app lock. It is available to user
// interfaces via the runtime database.
type Status struct {
	record.Base
	sync.Mutex

	// Enabled is set when a password is set.
	Enabled bool
	// Locked is set when changes are currently denied.
	Locked bool
}

func newStatus() *Status {
	s := &Status{}
	s.SetKey("runtime:" + statusRuntimeKey)
	s.UpdateMeta()
	return s
}

// publishStatus updates the status and pushes it to subscribers, if it changed.
// al.lock must be held.
func (al *AppLock) publishStatus() {
	al.status.Lock()
	defer al.status.Unlock()

	enabled, locked := al.enabled(), al.locked()
	if al.status.Enabled == enabled && al.status.Locked == locked {
		return
	}

	al.status.Enabled = enabled
	al.status.Locked = locked
	al.status.UpdateMeta()
	al.pushStatus(al.status)
}
