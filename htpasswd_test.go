package restserver

import (
	"os"
	"testing"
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

func TestMalformedHtpasswd(t *testing.T) {
	// bcrypt hash of "test"
	validHash := "$2y$05$z/OEmNQamd6m6LSegUErh.r/Owk9Xwmc5lxDheIuHY2Z7XiS6FtJm"
	// SHA hash of "test": {SHA}qUqP5cyxm6YcTAhz05Hph5gvu9M=
	shaHash := "{SHA}qUqP5cyxm6YcTAhz05Hph5gvu9M="

	// Build an htpasswd file mixing valid users with various malformed lines
	content := "" +
		"# This is a comment\n" +
		"\n" +                          // empty line
		"   \n" +                       // whitespace-only line
		"alice:" + validHash + "\n" +  // valid bcrypt user
		"\n" +                          // empty line between entries
		"bob:" + shaHash + "\n" +      // valid SHA user
		"noncolon_line\n" +             // no colon separator
		":somepassword\n" +             // empty username
		"  \n" +                        // another blank line
		"# another comment\n" +
		"charlie:" + validHash + "\n" + // another valid user
		"user with spaces:" + validHash + "\n" + // invalid username (spaces)
		"inv@lid!user:" + validHash + "\n" +      // invalid username (exclamation mark)
		"trailing:" + validHash + ":extra:fields\n" + // extra fields — should still work (user=trailing, hash=validHash)
		"\"unterminated\n" +             // unterminated quote — CSV parse error
		"delta:" + validHash + "\n"     // valid user after malformed line

	tmpfile, err := os.CreateTemp("", "rest-malformed-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.Remove(tmpfile.Name())

	if _, err := tmpfile.Write([]byte(content)); err != nil {
		t.Fatal(err)
	}
	if err := tmpfile.Close(); err != nil {
		t.Fatal(err)
	}

	htpass, err := NewHtpasswdFromFile(tmpfile.Name())
	if err != nil {
		t.Fatalf("NewHtpasswdFromFile should not fail on malformed file, got: %v", err)
	}

	// Valid users must authenticate
	validUsers := []string{"alice", "bob", "charlie", "trailing", "delta"}
	for _, user := range validUsers {
		if !htpass.Validate(user, "test") {
			t.Errorf("valid user %q should be able to authenticate", user)
		}
	}

	// Valid users must reject wrong passwords
	for _, user := range validUsers {
		if htpass.Validate(user, "wrong") {
			t.Errorf("valid user %q should reject wrong password", user)
		}
	}

	// Malformed / invalid usernames must NOT be authorized
	invalidUsers := []string{
		"",                  // empty username
		"noncolon_line",     // line had no colon, so no password hash stored
		"user with spaces",  // spaces in username
		"inv@lid!user",      // exclamation mark
		"unterminated",      // from the unterminated quote line
		"nonexistent",       // user that simply doesn't exist
	}
	for _, user := range invalidUsers {
		if htpass.Validate(user, "test") {
			t.Errorf("invalid/missing user %q should NOT be authorized", user)
		}
	}
}

func TestEmptyHtpasswdFile(t *testing.T) {
	// An htpasswd file with only empty lines and comments should load fine
	// but authorize nobody.
	content := "# comment only\n\n   \n# another comment\n"

	tmpfile, err := os.CreateTemp("", "rest-empty-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.Remove(tmpfile.Name())

	if _, err := tmpfile.Write([]byte(content)); err != nil {
		t.Fatal(err)
	}
	if err := tmpfile.Close(); err != nil {
		t.Fatal(err)
	}

	htpass, err := NewHtpasswdFromFile(tmpfile.Name())
	if err != nil {
		t.Fatalf("NewHtpasswdFromFile should not fail on empty htpasswd file, got: %v", err)
	}

	if htpass.Validate("anyuser", "anypass") {
		t.Error("empty htpasswd file should not authorize any user")
	}
}

func TestReloadAfterMalformedEdit(t *testing.T) {
	// Start with a valid file, then "edit" it to include malformed lines,
	// and verify Reload() still works and preserves valid users.
	validHash := "$2y$05$z/OEmNQamd6m6LSegUErh.r/Owk9Xwmc5lxDheIuHY2Z7XiS6FtJm"

	tmpfile, err := os.CreateTemp("", "rest-reload-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.Remove(tmpfile.Name())

	// Initial valid content
	if _, err := tmpfile.Write([]byte("alice:" + validHash + "\n")); err != nil {
		t.Fatal(err)
	}
	if err := tmpfile.Close(); err != nil {
		t.Fatal(err)
	}

	htpass, err := NewHtpasswdFromFile(tmpfile.Name())
	if err != nil {
		t.Fatalf("initial load failed: %v", err)
	}

	if !htpass.Validate("alice", "test") {
		t.Fatal("alice should authenticate before reload")
	}

	// Overwrite with mixed content
	mixed := "\n\nalice:" + validHash + "\nbadline\n\nbob:" + validHash + "\n"
	if err := os.WriteFile(tmpfile.Name(), []byte(mixed), 0600); err != nil {
		t.Fatal(err)
	}

	// Force a reload
	if err := htpass.Reload(); err != nil {
		t.Fatalf("Reload should succeed despite malformed lines, got: %v", err)
	}

	// Valid users survive the reload
	if !htpass.Validate("alice", "test") {
		t.Error("alice should still authenticate after reload")
	}
	if !htpass.Validate("bob", "test") {
		t.Error("bob should authenticate after reload")
	}

	// Malformed line did not create a user
	if htpass.Validate("badline", "") {
		t.Error("'badline' should not be a valid user")
	}
}
