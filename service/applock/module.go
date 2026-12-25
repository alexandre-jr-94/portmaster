// Package applock protects the Portmaster from unintended changes with a
// password.
//
// It is made for computers that are used by people who might change settings
// without understanding the consequences, for example people living with
// dementia. A caregiver sets a password and from then on the Portmaster is locked
// by default: It keeps protecting the device and can be observed, but nothing can
// be changed, paused or shut down through any of its interfaces - the UI, the
// tray menu, notifications or the API.
//
// The lock is enforced by the core service - see api.SetChangeLock. Hiding things
// in the user interface is only there for convenience.
//
// The lock is not a defense against an attacker with administrative access to the
// device. This is also how to recover from a forgotten password: Delete the
// password file (FileName in the data directory) as an administrator and restart
// the Portmaster.
package applock

import (
	"errors"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"

	"github.com/safing/portmaster/base/api"
	"github.com/safing/portmaster/base/database/record"
	"github.com/safing/portmaster/base/runtime"
	"github.com/safing/portmaster/service/mgr"
)

// FileName is the name of the file in the data directory that holds the hashed
// password. No password is set, if it does not exist.
const FileName = "app-lock.json"

// AppLock protects the Portmaster from unintended changes with a password.
type AppLock struct {
	mgr      *mgr.Manager
	instance instance

	// passwordOpLock makes sure that only one operation that checks or changes the
	// password is running at a time. If needed, it must be acquired before lock.
	passwordOpLock sync.Mutex

	// lock locks everything below.
	// It must not be held for long, as it is needed for every write request.
	lock sync.Mutex

	// password is the currently set password. The app lock is disabled if nil.
	password *passwordHash
	// damaged is set when there is a password file, but it could not be loaded.
	damaged bool

	// unlockedUntil defines until when changes are permitted.
	unlockedUntil   time.Time
	autoLockRunning bool

	failedAttempts int
	blockedUntil   time.Time

	status     *Status
	pushStatus runtime.PushFunc
}

// Manager returns the module manager.
func (al *AppLock) Manager() *mgr.Manager {
	return al.mgr
}

// Start starts the module.
func (al *AppLock) Start() error {
	return nil
}

// Stop stops the module.
func (al *AppLock) Stop() error {
	return nil
}

var (
	shimLoaded atomic.Bool

	errOnlyOneInstance = errors.New("only one instance allowed")
)

// New returns a new AppLock module.
// The lock is already in effect when New returns, so that there is no gap between
// the API becoming available and the module being started.
func New(instance instance) (*AppLock, error) {
	if !shimLoaded.CompareAndSwap(false, true) {
		return nil, errOnlyOneInstance
	}

	al := newAppLock(instance)
	al.load()

	var err error
	al.pushStatus, err = runtime.Register(statusRuntimeKey, runtime.ProvideRecord(al.status))
	if err != nil {
		return nil, err
	}
	err = al.registerAPIEndpoints()
	if err != nil {
		return nil, err
	}
	api.SetChangeLock(al.IsLocked)

	return al, nil
}

func newAppLock(instance instance) *AppLock {
	return &AppLock{
		mgr:        mgr.New("AppLock"),
		instance:   instance,
		status:     newStatus(),
		pushStatus: func(...record.Record) {},
	}
}

func (al *AppLock) filePath() string {
	return filepath.Join(al.instance.DataDir(), FileName)
}

type instance interface {
	DataDir() string
}
