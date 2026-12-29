package applock

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/safing/portmaster/base/api"
)

var errInvalidRequest = errors.New("invalid request data")

type (
	unlockRequest struct {
		Password string `json:"password"`
	}

	setPasswordRequest struct {
		Current string `json:"current"`
		New     string `json:"new"`
	}

	removePasswordRequest struct {
		Current string `json:"current"`
	}
)

func (al *AppLock) registerAPIEndpoints() error {
	endpoints := []api.Endpoint{
		{
			Path:  "applock/unlock",
			Write: api.PermitAdmin,
			ActionFunc: func(ar *api.Request) (msg string, err error) {
				req := &unlockRequest{}
				err = parseRequest(ar, req)
				if err != nil {
					return "", err
				}
				return "unlocked", withHTTPStatus(al.Unlock(req.Password))
			},
			Name:               "Unlock Portmaster",
			Description:        "Permit changes, until locked again. Expects JSON with the `password`.",
			AllowedWhileLocked: true,
		},
		{
			Path:  "applock/lock",
			Write: api.PermitAdmin,
			ActionFunc: func(_ *api.Request) (msg string, err error) {
				return "locked", withHTTPStatus(al.Lock())
			},
			Name:               "Lock Portmaster",
			Description:        "Deny any changes until unlocked with the password.",
			AllowedWhileLocked: true,
		},
		{
			Path:  "applock/keep-alive",
			Write: api.PermitAdmin,
			ActionFunc: func(_ *api.Request) (msg string, err error) {
				return "idle timeout restarted", withHTTPStatus(al.KeepAlive())
			},
			Name:        "Keep Portmaster Unlocked",
			Description: "Report user activity in order to restart the idle timeout. Does not unlock.",
		},
		{
			Path:  "applock/password/set",
			Write: api.PermitAdmin,
			ActionFunc: func(ar *api.Request) (msg string, err error) {
				req := &setPasswordRequest{}
				err = parseRequest(ar, req)
				if err != nil {
					return "", err
				}
				return "password set", withHTTPStatus(al.SetPassword(req.Current, req.New))
			},
			Name:        "Set App Lock Password",
			Description: "Set or change the password that protects the Portmaster from changes. Expects JSON with the `new` password, and the `current` password if one is set.",
		},
		{
			Path:  "applock/password/remove",
			Write: api.PermitAdmin,
			ActionFunc: func(ar *api.Request) (msg string, err error) {
				req := &removePasswordRequest{}
				err = parseRequest(ar, req)
				if err != nil {
					return "", err
				}
				return "password removed", withHTTPStatus(al.RemovePassword(req.Current))
			},
			Name:        "Remove App Lock Password",
			Description: "Remove the password and with it the protection from changes. Expects JSON with the `current` password.",
		},
	}

	for _, endpoint := range endpoints {
		err := api.RegisterEndpoint(endpoint)
		if err != nil {
			return err
		}
	}
	return nil
}

func parseRequest(ar *api.Request, req any) error {
	err := json.Unmarshal(ar.InputData, req)
	if err != nil {
		// Do not return the original error, as it might include parts of the password.
		return api.ErrorWithStatus(errInvalidRequest, http.StatusBadRequest)
	}
	return nil
}

// withHTTPStatus adds a HTTP status to errors, so that user interfaces can tell
// them apart.
func withHTTPStatus(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, ErrInvalidPassword):
		return api.ErrorWithStatus(err, http.StatusBadRequest)
	case errors.Is(err, ErrWrongPassword):
		return api.ErrorWithStatus(err, http.StatusForbidden)
	case errors.Is(err, ErrNotEnabled):
		return api.ErrorWithStatus(err, http.StatusConflict)
	case errors.Is(err, api.ErrChangesLocked):
		return api.ErrorWithStatus(err, http.StatusLocked)
	case errors.Is(err, ErrTooManyAttempts):
		return api.ErrorWithStatus(err, http.StatusTooManyRequests)
	default:
		return err // Internal server error.
	}
}
