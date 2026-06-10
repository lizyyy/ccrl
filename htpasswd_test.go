package restserver

import (
	"os"
	"testing"
	"time"
)

func TestValidate(t *testing.T) {
	user := "restic"
	pwd := "$2y$05$z/OEmNQamd6m6LSegUErh.r/Owk9Xwmc5lxDheIuHY2Z7XiS6FtJm"
	rawPwd := "test"
	wrongPwd := "wrong"

	tmpfile, err := os.CreateTemp("", "rest-validate-")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = tmpfile.Write([]byte(user + ":" + pwd + "\n")); err != nil {
		t.Fatal(err)
	}
	if err = tmpfile.Close(); err != nil {
		t.Fatal(err)
	}

	htpass, err := NewHtpasswdFromFile(tmpfile.Name())
	if err != nil {
		t.Fatal(err)
	}

	for i := 0; i < 10; i++ {
		isValid := htpass.Validate(user, rawPwd)
		if !isValid {
			t.Fatal("correct password not accepted")
		}

		isValid = htpass.Validate(user, wrongPwd)
		if isValid {
			t.Fatal("wrong password accepted")
		}
	}

	if err = os.Remove(tmpfile.Name()); err != nil {
		t.Fatal(err)
	}
}

func TestCacheExpiration(t *testing.T) {
	user := "restic"
	pwd := "$2y$05$z/OEmNQamd6m6LSegUErh.r/Owk9Xwmc5lxDheIuHY2Z7XiS6FtJm"
	rawPwd := "test"

	tmpfile, err := os.CreateTemp("", "rest-cache-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.Remove(tmpfile.Name())
	if _, err = tmpfile.Write([]byte(user + ":" + pwd + "\n")); err != nil {
		t.Fatal(err)
	}
	if err = tmpfile.Close(); err != nil {
		t.Fatal(err)
	}

	htpass, err := NewHtpasswdFromFile(tmpfile.Name())
	if err != nil {
		t.Fatal(err)
	}

	// --- Scenario 1: expired entry should be removed ---

	// First validate to populate the cache.
	if !htpass.Validate(user, rawPwd) {
		t.Fatal("correct password not accepted")
	}

	// Verify cache was populated.
	htpass.mutex.Lock()
	if _, ok := htpass.cache[user]; !ok {
		htpass.mutex.Unlock()
		t.Fatal("expected cache entry to exist after successful validation")
	}
	// Force-expire the entry so we don't have to wait PasswordCacheDuration.
	htpass.cache[user] = cacheEntry{
		verifier: htpass.cache[user].verifier,
		expiry:   time.Now().Add(-time.Second),
	}
	htpass.mutex.Unlock()

	htpass.cleanExpiredCache()

	// Expired entry must be gone.
	htpass.mutex.Lock()
	_, expired := htpass.cache[user]
	htpass.mutex.Unlock()
	if expired {
		t.Fatal("expired cache entry was not removed by cleanExpiredCache")
	}

	// After expiry, Validate must still work (falls through to bcrypt).
	if !htpass.Validate(user, rawPwd) {
		t.Fatal("correct password not accepted after cache expiration")
	}

	// --- Scenario 2: non-expired entry must survive cleanup ---

	// Cache was just repopulated by the Validate above.
	htpass.mutex.Lock()
	if _, ok := htpass.cache[user]; !ok {
		htpass.mutex.Unlock()
		t.Fatal("expected cache entry to exist after re-validation")
	}
	htpass.mutex.Unlock()

	htpass.cleanExpiredCache()

	htpass.mutex.Lock()
	entry, ok := htpass.cache[user]
	htpass.mutex.Unlock()
	if !ok {
		t.Fatal("non-expired cache entry was incorrectly removed by cleanExpiredCache")
	}
	if len(entry.verifier) == 0 {
		t.Fatal("non-expired cache entry verifier was zeroed")
	}

	// --- Scenario 3: cache fast-path still returns correct result ---
	if !htpass.Validate(user, rawPwd) {
		t.Fatal("correct password not accepted via cache hit")
	}
	if htpass.Validate(user, "wrong") {
		t.Fatal("wrong password accepted via cache")
	}
}
