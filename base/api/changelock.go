package api

import (
	"errors"
	"net/http"
	"sync/atomic"
)

// ErrChangesLocked is returned when a request would change something, but
// changes are currently locked.
var ErrChangesLocked = errors.New("changes are locked: unlock the Portmaster first")

// changesLockedFn holds the function set via SetChangeLock.
var changesLockedFn atomic.Pointer[func() bool]

// ChangeLockExempter may be implemented by handlers in order to accept write
// requests even while changes are locked.
type ChangeLockExempter interface {
	AllowedWhileLocked(r *http.Request) bool
}

// SetChangeLock sets a function that reports whether changes are currently
// locked. While they are, the API still serves read requests, but denies
// everything else, unless it is explicitly exempted:
//   - HTTP: All requests using a write method, unless the handler implements
//     ChangeLockExempter - see Endpoint.AllowedWhileLocked.
//   - Database (websocket): create, update, insert and delete.
//
// The lock applies in addition to the regular authentication and does not
// depend on it. It also applies in development mode.
//
// The function is called for every write request and must not block.
func SetChangeLock(isLocked func() bool) {
	changesLockedFn.Store(&isLocked)
}

func changesLocked() bool {
	fn := changesLockedFn.Load()
	return fn != nil && (*fn)()
}

func isAllowedWhileLocked(r *http.Request, handler http.Handler) bool {
	exempter, ok := handler.(ChangeLockExempter)
	return ok && exempter.AllowedWhileLocked(r)
}
