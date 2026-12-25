package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

//nolint:paralleltest // Changes global state.
func TestChangeLock(t *testing.T) {
	var locked bool
	SetChangeLock(func() bool { return locked })
	t.Cleanup(func() { changesLockedFn.Store(nil) })

	var calls int
	register := func(path string, allowedWhileLocked bool) {
		t.Helper()
		require.NoError(t, RegisterEndpoint(Endpoint{
			Path:               path,
			Read:               PermitAnyone,
			Write:              PermitAnyone,
			AllowedWhileLocked: allowedWhileLocked,
			ActionFunc: func(_ *Request) (msg string, err error) {
				calls++
				return successMsg, nil
			},
		}))
	}
	const (
		regular  = "test/changelock/regular"
		exempted = "test/changelock/exempted"
	)
	register(regular, false)
	register(exempted, true)

	testHandler := &mainHandler{mux: mainMux}
	request := func(method, path string) (status int, handlerCalled bool) {
		calls = 0
		w := httptest.NewRecorder()
		testHandler.ServeHTTP(w, httptest.NewRequest(method, apiV1Path+path, nil))
		return w.Code, calls > 0
	}

	writeMethods := []string{http.MethodPost, http.MethodPut, http.MethodDelete}

	for _, test := range []struct {
		name          string
		locked        bool
		path          string
		methods       []string
		expectStatus  int
		expectHandled bool
	}{
		{"unlocked write", false, regular, writeMethods, http.StatusOK, true},
		{"locked read", true, regular, []string{http.MethodGet}, http.StatusOK, true},
		{"locked write", true, regular, writeMethods, http.StatusLocked, false},
		{"locked exempted write", true, exempted, writeMethods, http.StatusOK, true},
		{"locked write to unknown", true, "test/changelock/unknown", writeMethods, http.StatusNotFound, false},
	} {
		for _, method := range test.methods {
			locked = test.locked
			status, handled := request(method, test.path)
			assert.Equal(t, test.expectStatus, status, "%s: %s", test.name, method)
			assert.Equal(t, test.expectHandled, handled, "%s: %s", test.name, method)
		}
	}
}

//nolint:paralleltest // Changes global state.
func TestChangeLockDatabaseAPI(t *testing.T) {
	var locked bool
	SetChangeLock(func() bool { return locked })
	t.Cleanup(func() { changesLockedFn.Store(nil) })

	var reply string
	dbAPI := CreateDatabaseAPI(func(data []byte) { reply = string(data) })

	for name, change := range map[string]func(key string){
		"db create": func(key string) { dbAPI.handlePut([]byte("1"), key, []byte(`J{"Value":true}`), true) },
		"db update": func(key string) { dbAPI.handlePut([]byte("1"), key, []byte(`J{"Value":true}`), false) },
		"db insert": func(key string) { dbAPI.handleInsert([]byte("1"), key, []byte(`{"Value":true}`)) },
		"db delete": func(key string) { dbAPI.handleDelete([]byte("1"), key) },
	} {
		isDenied := func(key string) bool {
			reply = ""
			change(key)
			require.NotEmpty(t, reply, name)
			return strings.Contains(reply, ErrChangesLocked.Error())
		}

		locked = true
		assert.True(t, isDenied("config:spn/enable"), "%s must be denied while locked", name)
		assert.True(t, isDenied("notifications:all/filter:prompt-1"), "%s must be denied while locked", name)
		// Bridged requests are checked by the endpoint handling instead.
		assert.False(t, isDenied("api:control/resume"), "%s must be bridged while locked", name)

		locked = false
		assert.False(t, isDenied("config:spn/enable"), "%s must not be denied while unlocked", name)
	}
}
