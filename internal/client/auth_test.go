package client

import (
	"encoding/base64"
	"fmt"
	"testing"
	"time"
)

func fakeJWT(exp int64) string {
	payload := base64.RawURLEncoding.EncodeToString([]byte(fmt.Sprintf(`{"sub":"x","exp":%d}`, exp)))
	return "h." + payload + ".s"
}

func TestRefreshTimeUsesExpClaim(t *testing.T) {
	now := time.Unix(1_000_000, 0)
	got := refreshTime(fakeJWT(now.Add(30*time.Minute).Unix()), now)
	if want := now.Add(29 * time.Minute); !got.Equal(want) {
		t.Errorf("refresh at %v, want %v", got, want)
	}
	// Short-lived tokens refresh halfway through.
	got = refreshTime(fakeJWT(now.Add(60*time.Second).Unix()), now)
	if want := now.Add(30 * time.Second); !got.Equal(want) {
		t.Errorf("short token refresh at %v, want %v", got, want)
	}
	// Unparseable tokens fall back to 15 minutes.
	if got := refreshTime("opaque", now); !got.Equal(now.Add(15 * time.Minute)) {
		t.Errorf("fallback refresh at %v", got)
	}
}

func TestApplyErrorIsNotNotFound(t *testing.T) {
	err := &ApplyError{Err: &APIError{StatusCode: 404}}
	if !IsApplyError(err) {
		t.Error("IsApplyError")
	}
	if IsNotFound(err) {
		t.Error("a 404 from the config apply must not look like a missing object")
	}
	if !IsNotFound(&APIError{StatusCode: 404}) {
		t.Error("a plain 404 is not found")
	}
}
