package applock

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"time"
	"unicode/utf8"

	"github.com/safing/portmaster/base/api"
	"github.com/safing/portmaster/service/mgr"
)

const (
	// idleTimeout defines for how long the Portmaster stays unlocked without any
	// user activity.
	idleTimeout = 5 * time.Minute

	// autoLockCheckInterval defines how often the timeout is checked in order to
	// inform the user interfaces. Requests always check the timeout themselves.
	autoLockCheckInterval = time.Second

	// After maxFailedAttempts, every further failed attempt needs to wait for
	// failedAttemptDelay. This is kept rather short, as people that are confused
	// might just try things and that must not lock out the caregiver for long.
	maxFailedAttempts  = 5
	failedAttemptDelay = 30 * time.Second

	minPasswordLength = 4   // characters
	maxPasswordLength = 256 // characters
)

// Errors.
var (
	ErrWrongPassword   = errors.New("wrong password")
	ErrTooManyAttempts = errors.New("too many failed attempts, please wait a moment")
	ErrInvalidPassword = errors.New("the password must have between 4 and 256 characters")
	ErrNotEnabled      = errors.New("no password is set")
	ErrDamaged         = errors.New("the password file is damaged: delete " + FileName + " in the data directory as an administrator and restart the Portmaster")
)

// load loads the password from disk.
// If a password file exists, but cannot be used, the Portmaster stays locked:
// Otherwise a damaged file would silently remove the protection.
func (al *AppLock) load() {
	ph, err := loadPasswordHash(al.filePath())
	if err != nil {
		al.mgr.Error("failed to load password file, staying locked: delete it as an administrator and restart to recover", "file", al.filePath(), "err", err)
	}

	al.lock.Lock()
	defer al.lock.Unlock()

	al.password = ph
	al.damaged = err != nil
	al.publishStatus()
}

// IsEnabled returns whether a password is set.
func (al *AppLock) IsEnabled() bool {
	al.lock.Lock()
	defer al.lock.Unlock()

	return al.enabled()
}

// IsLocked returns whether changes are currently denied.
func (al *AppLock) IsLocked() bool {
	al.lock.Lock()
	defer al.lock.Unlock()

	return al.locked()
}

// enabled returns whether a password is set. al.lock must be held.
func (al *AppLock) enabled() bool {
	return al.password != nil || al.damaged
}

// locked returns whether changes are currently denied. al.lock must be held.
func (al *AppLock) locked() bool {
	if !al.enabled() {
		return false
	}

	// Check both the monotonic and the wall clock and use what expires first.
	// The monotonic clock might not advance while the system is suspended, while
	// the wall clock might be set back.
	now := time.Now()
	return !now.Before(al.unlockedUntil) || !now.Round(0).Before(al.unlockedUntil.Round(0))
}

// Unlock permits changes until the Portmaster is locked again, which happens
// automatically when it is not used for some time.
func (al *AppLock) Unlock(password string) error {
	al.passwordOpLock.Lock()
	defer al.passwordOpLock.Unlock()

	if !al.IsEnabled() {
		return nil
	}
	err := al.checkPassword(password)
	if err != nil {
		return err
	}

	al.lock.Lock()
	defer al.lock.Unlock()

	al.extend()
	al.mgr.Info("unlocked")
	return nil
}

// Lock denies any changes until unlocked with the password.
func (al *AppLock) Lock() error {
	al.lock.Lock()
	defer al.lock.Unlock()

	if !al.enabled() {
		return ErrNotEnabled
	}

	if !al.locked() {
		al.mgr.Info("locked")
	}
	al.unlockedUntil = time.Time{}
	al.publishStatus()
	return nil
}

// KeepAlive restarts the idle timeout because of user activity.
// It cannot be used to unlock.
func (al *AppLock) KeepAlive() error {
	al.lock.Lock()
	defer al.lock.Unlock()

	switch {
	case !al.enabled():
		return ErrNotEnabled
	case al.locked():
		return api.ErrChangesLocked
	}

	al.extend()
	return nil
}

// SetPassword enables the app lock with the given password. If a password is
// already set, it is required in order to change it - even when unlocked.
// The Portmaster is unlocked afterwards.
func (al *AppLock) SetPassword(current, password string) error {
	if !utf8.ValidString(password) ||
		utf8.RuneCountInString(password) < minPasswordLength ||
		utf8.RuneCountInString(password) > maxPasswordLength {
		return ErrInvalidPassword
	}

	al.passwordOpLock.Lock()
	defer al.passwordOpLock.Unlock()

	if al.IsEnabled() {
		err := al.checkPassword(current)
		if err != nil {
			return err
		}
	}

	ph, err := hashPassword(password)
	if err != nil {
		return err
	}
	err = ph.save(al.filePath())
	if err != nil {
		return fmt.Errorf("failed to save password: %w", err)
	}

	al.lock.Lock()
	defer al.lock.Unlock()

	al.password = ph
	al.extend()
	al.mgr.Info("password set")
	return nil
}

// RemovePassword disables the app lock. The current password is required, even
// when unlocked.
func (al *AppLock) RemovePassword(current string) error {
	al.passwordOpLock.Lock()
	defer al.passwordOpLock.Unlock()

	if !al.IsEnabled() {
		return ErrNotEnabled
	}
	err := al.checkPassword(current)
	if err != nil {
		return err
	}

	err = os.Remove(al.filePath())
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("failed to remove password: %w", err)
	}

	al.lock.Lock()
	defer al.lock.Unlock()

	al.password = nil
	al.unlockedUntil = time.Time{}
	al.publishStatus()
	al.mgr.Info("password removed")
	return nil
}

// checkPassword checks the given password against the currently set password.
// al.passwordOpLock must be held, al.lock must not be held.
func (al *AppLock) checkPassword(password string) error {
	al.lock.Lock()
	ph, damaged, blockedUntil := al.password, al.damaged, al.blockedUntil
	al.lock.Unlock()

	switch {
	case damaged:
		return ErrDamaged
	case time.Now().Before(blockedUntil):
		return ErrTooManyAttempts
	}

	// This is slow on purpose, so do not hold the lock.
	ok := utf8.RuneCountInString(password) <= maxPasswordLength && ph.matches(password)

	al.lock.Lock()
	defer al.lock.Unlock()

	if !ok {
		al.failedAttempts++
		al.mgr.Warn("wrong password entered", "failedAttempts", al.failedAttempts)
		if al.failedAttempts >= maxFailedAttempts {
			al.blockedUntil = time.Now().Add(failedAttemptDelay)
		}
		return ErrWrongPassword
	}

	al.failedAttempts = 0
	al.blockedUntil = time.Time{}
	return nil
}

// extend unlocks for the duration of the idle timeout. al.lock must be held.
func (al *AppLock) extend() {
	al.unlockedUntil = time.Now().Add(idleTimeout)
	al.publishStatus()

	if al.autoLockRunning {
		return
	}
	al.autoLockRunning = true
	al.mgr.Go("auto-lock", al.autoLockWorker)
}

// autoLockWorker informs about the lock being engaged after the idle timeout.
func (al *AppLock) autoLockWorker(w *mgr.WorkerCtx) error {
	ticker := time.NewTicker(autoLockCheckInterval)
	defer ticker.Stop()

	for {
		select {
		case <-w.Done():
			return nil
		case <-ticker.C:
			if al.checkAutoLock() {
				return nil
			}
		}
	}
}

// checkAutoLock publishes the status and returns whether the auto-lock worker is
// done.
func (al *AppLock) checkAutoLock() (done bool) {
	al.lock.Lock()
	defer al.lock.Unlock()

	al.publishStatus()
	if !al.enabled() || al.locked() {
		al.autoLockRunning = false
		return true
	}
	return false
}
