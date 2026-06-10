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

func TestCacheExpirySweep(t *testing.T) {
	user := "restic"
	pwd := "$2y$05$z/OEmNQamd6m6LSegUErh.r/Owk9Xwmc5lxDheIuHY2Z7XiS6FtJm"
	rawPwd := "test"

	tmpfile, err := os.CreateTemp("", "rest-cache-expiry-")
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

	// Successful auth populates the cache
	if !htpass.Validate(user, rawPwd) {
		t.Fatal("correct password not accepted")
	}

	htpass.mutex.Lock()
	if _, ok := htpass.cache[user]; !ok {
		htpass.mutex.Unlock()
		t.Fatal("cache entry not created after successful auth")
	}
	htpass.mutex.Unlock()

	// Sweep must NOT remove an unexpired entry
	htpass.sweepExpiredCache()

	htpass.mutex.Lock()
	if _, ok := htpass.cache[user]; !ok {
		htpass.mutex.Unlock()
		t.Fatal("unexpired cache entry was removed by sweep")
	}
	htpass.mutex.Unlock()

	// Force the entry to be expired (set expiry to the past)
	htpass.mutex.Lock()
	entry := htpass.cache[user]
	htpass.cache[user] = cacheEntry{
		verifier: entry.verifier,
		expiry:   time.Now().Add(-time.Second),
	}
	htpass.mutex.Unlock()

	// Sweep must remove the expired entry
	htpass.sweepExpiredCache()

	htpass.mutex.Lock()
	if _, ok := htpass.cache[user]; ok {
		htpass.mutex.Unlock()
		t.Fatal("expired cache entry was not removed by sweep")
	}
	htpass.mutex.Unlock()
}
