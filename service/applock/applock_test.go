package applock

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/safing/portmaster/base/api"
	"github.com/safing/portmaster/base/database/record"
)

type testInstance struct {
	dataDir string
}

func (i *testInstance) DataDir() string { return i.dataDir }

const testPassword = "senha do cuidador" //nolint:gosec // Just for testing.

// startTestLock returns an app lock that uses the given data dir, as if the
// service was just started.
func startTestLock(t *testing.T, dataDir string) *AppLock {
	t.Helper()

	al := newAppLock(&testInstance{dataDir: dataDir})
	t.Cleanup(al.mgr.Cancel)
	al.load()
	return al
}

// expireIdleTimeout pretends that the idle timeout has passed.
func expireIdleTimeout(al *AppLock) {
	al.lock.Lock()
	defer al.lock.Unlock()

	al.unlockedUntil = time.Now().Add(-time.Millisecond)
}

func TestDisabledByDefault(t *testing.T) {
	t.Parallel()

	al := startTestLock(t, t.TempDir())
	assert.False(t, al.IsEnabled())
	assert.False(t, al.IsLocked())

	assert.NoError(t, al.Unlock(""))
	assert.ErrorIs(t, al.Lock(), ErrNotEnabled)
	assert.ErrorIs(t, al.KeepAlive(), ErrNotEnabled)
	assert.ErrorIs(t, al.RemovePassword(""), ErrNotEnabled)
	assert.False(t, al.IsLocked())
}

func TestLockAndUnlock(t *testing.T) {
	t.Parallel()

	al := startTestLock(t, t.TempDir())
	require.NoError(t, al.SetPassword("", testPassword))
	assert.True(t, al.IsEnabled())
	assert.False(t, al.IsLocked(), "must stay unlocked after setting the password")

	require.NoError(t, al.Lock())
	assert.True(t, al.IsLocked())

	assert.ErrorIs(t, al.KeepAlive(), api.ErrChangesLocked)
	assert.True(t, al.IsLocked(), "keep alive must not unlock")

	for _, wrong := range []string{"", "Senha do cuidador", testPassword + " "} {
		assert.ErrorIs(t, al.Unlock(wrong), ErrWrongPassword)
		assert.True(t, al.IsLocked())
	}

	require.NoError(t, al.Unlock(testPassword))
	assert.False(t, al.IsLocked())
}

func TestIdleTimeout(t *testing.T) {
	t.Parallel()

	al := startTestLock(t, t.TempDir())
	require.NoError(t, al.SetPassword("", testPassword))

	// Activity restarts the timeout.
	al.lock.Lock()
	al.unlockedUntil = time.Now().Add(time.Minute)
	al.lock.Unlock()
	require.NoError(t, al.KeepAlive())
	al.lock.Lock()
	assert.Greater(t, time.Until(al.unlockedUntil), idleTimeout-time.Minute)
	al.lock.Unlock()

	expireIdleTimeout(al)
	assert.True(t, al.IsLocked(), "must be locked right after the timeout")

	// The wall clock advances during a system suspend, the monotonic might not.
	require.NoError(t, al.Unlock(testPassword))
	al.lock.Lock()
	al.unlockedUntil = time.Now().Round(0).Add(-time.Second)
	al.lock.Unlock()
	assert.True(t, al.IsLocked(), "must respect wall clock")
}

func TestStatusUpdates(t *testing.T) {
	t.Parallel()

	type update struct{ enabled, locked bool }
	updates := make(chan update, 10)
	expect := func(enabled, locked bool) {
		t.Helper()
		select {
		case u := <-updates:
			assert.Equal(t, update{enabled, locked}, u)
		case <-time.After(5 * time.Second):
			t.Fatal("missing status update")
		}
	}

	al := startTestLock(t, t.TempDir())
	al.pushStatus = func(records ...record.Record) {
		for range records {
			updates <- update{al.status.Enabled, al.status.Locked}
		}
	}

	require.NoError(t, al.SetPassword("", testPassword))
	expect(true, false)
	require.NoError(t, al.Lock())
	expect(true, true)
	require.NoError(t, al.Unlock(testPassword))
	expect(true, false)

	// Subscribers are informed when locking automatically.
	expireIdleTimeout(al)
	expect(true, true)

	require.NoError(t, al.RemovePassword(testPassword))
	expect(false, false)
	assert.Empty(t, updates, "must only push when something changed")
}

func TestPersistence(t *testing.T) {
	t.Parallel()

	dataDir := t.TempDir()
	path := filepath.Join(dataDir, FileName)
	al := startTestLock(t, dataDir)
	require.NoError(t, al.SetPassword("", testPassword))

	// The password itself must not be saved.
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.NotContains(t, string(data), testPassword)

	// Always locked after a restart.
	al = startTestLock(t, dataDir)
	assert.True(t, al.IsLocked())
	assert.ErrorIs(t, al.Unlock("wrong"), ErrWrongPassword)
	require.NoError(t, al.Unlock(testPassword))

	// Stays disabled after removing the password.
	require.NoError(t, al.RemovePassword(testPassword))
	assert.NoFileExists(t, path)
	al = startTestLock(t, dataDir)
	assert.False(t, al.IsEnabled())
	assert.False(t, al.IsLocked())
}

func TestChangePassword(t *testing.T) {
	t.Parallel()

	const newPassword = "another password"

	dataDir := t.TempDir()
	al := startTestLock(t, dataDir)

	// Check password requirements.
	assert.ErrorIs(t, al.SetPassword("", ""), ErrInvalidPassword)
	assert.ErrorIs(t, al.SetPassword("", "ção"), ErrInvalidPassword)
	assert.ErrorIs(t, al.SetPassword("", strings.Repeat("a", maxPasswordLength+1)), ErrInvalidPassword)
	assert.False(t, al.IsEnabled())
	require.NoError(t, al.SetPassword("", "açãó"))
	require.NoError(t, al.SetPassword("açãó", testPassword))

	// The current password is needed even when unlocked.
	assert.False(t, al.IsLocked())
	assert.ErrorIs(t, al.SetPassword("", newPassword), ErrWrongPassword)
	assert.ErrorIs(t, al.RemovePassword(""), ErrWrongPassword)

	require.NoError(t, al.SetPassword(testPassword, newPassword))
	al = startTestLock(t, dataDir)
	assert.ErrorIs(t, al.Unlock(testPassword), ErrWrongPassword)
	assert.NoError(t, al.Unlock(newPassword))
}

func TestFailedAttempts(t *testing.T) {
	t.Parallel()

	al := startTestLock(t, t.TempDir())
	require.NoError(t, al.SetPassword("", testPassword))
	require.NoError(t, al.Lock())

	for range maxFailedAttempts {
		assert.ErrorIs(t, al.Unlock("wrong"), ErrWrongPassword)
	}
	assert.ErrorIs(t, al.Unlock(testPassword), ErrTooManyAttempts, "correct password must be denied too")
	assert.ErrorIs(t, al.RemovePassword(testPassword), ErrTooManyAttempts)
	assert.True(t, al.IsLocked())

	// Works again after the delay.
	al.lock.Lock()
	assert.LessOrEqual(t, time.Until(al.blockedUntil), failedAttemptDelay)
	al.blockedUntil = time.Now()
	al.lock.Unlock()
	require.NoError(t, al.Unlock(testPassword))

	// Attempts are counted from the start again.
	assert.ErrorIs(t, al.SetPassword("wrong", testPassword), ErrWrongPassword)
	assert.NoError(t, al.SetPassword(testPassword, testPassword))
}

func TestDamagedFile(t *testing.T) {
	t.Parallel()

	for name, content := range map[string]string{
		"empty":             ``,
		"not json":          `not json`,
		"no data":           `{}`,
		"unknown algorithm": `{"algorithm":"none","time":1,"memory":1,"threads":1,"salt":"AAAAAAAAAAAAAAAAAAAAAA==","hash":"AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA="}`,
		"zero parameters":   `{"algorithm":"argon2id","salt":"AAAAAAAAAAAAAAAAAAAAAA==","hash":"AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA="}`,
		"empty hash":        `{"algorithm":"argon2id","time":1,"memory":1,"threads":1,"salt":"AAAAAAAAAAAAAAAAAAAAAA==","hash":""}`,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			dataDir := t.TempDir()
			path := filepath.Join(dataDir, FileName)
			require.NoError(t, os.WriteFile(path, []byte(content), 0o0600))

			al := startTestLock(t, dataDir)
			assert.True(t, al.IsLocked(), "must stay locked")
			assert.ErrorIs(t, al.Unlock(""), ErrDamaged)
			assert.ErrorIs(t, al.SetPassword("", testPassword), ErrDamaged)
			assert.ErrorIs(t, al.RemovePassword(""), ErrDamaged)
			assert.True(t, al.IsLocked())

			// Recover by deleting the file and restarting.
			require.NoError(t, os.Remove(path))
			al = startTestLock(t, dataDir)
			assert.False(t, al.IsEnabled())
			assert.False(t, al.IsLocked())
		})
	}
}
