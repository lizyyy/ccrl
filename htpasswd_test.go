package restserver

import (
	"os"
	"testing"
)

func TestMalformedLines(t *testing.T) {
	// bcrypt hash for "test"
	pwd := "$2y$05$z/OEmNQamd6m6LSegUErh.r/Owk9Xwmc5lxDheIuHY2Z7XiS6FtJm"

	content := "" +
		"alice:" + pwd + "\n" +
		"\n" + // empty line
		"   \n" + // whitespace-only line
		"nocolon\n" + // no colon separator
		":\n" + // empty user and password
		":orphanpwd\n" + // empty username with password
		"emptypass:\n" + // username with empty password
		"bob:" + pwd + "\n" +
		"# comment line\n" +
		"\n" // trailing empty line

	tmpfile, err := os.CreateTemp("", "rest-malformed-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.Remove(tmpfile.Name())

	if _, err = tmpfile.Write([]byte(content)); err != nil {
		t.Fatal(err)
	}
	if err = tmpfile.Close(); err != nil {
		t.Fatal(err)
	}

	htpass, err := NewHtpasswdFromFile(tmpfile.Name())
	if err != nil {
		t.Fatalf("NewHtpasswdFromFile should not fail on malformed lines: %v", err)
	}

	// Valid users must authenticate
	if !htpass.Validate("alice", "test") {
		t.Error("alice with correct password should be accepted")
	}
	if !htpass.Validate("bob", "test") {
		t.Error("bob with correct password should be accepted")
	}

	// Valid users must reject wrong password
	if htpass.Validate("alice", "wrong") {
		t.Error("alice with wrong password should be rejected")
	}

	// Invalid / malformed entries must never authenticate
	for _, user := range []string{"", "nocolon", "emptypass", "orphanpwd"} {
		if htpass.Validate(user, "test") {
			t.Errorf("user %q from a malformed line should not authenticate", user)
		}
	}
}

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
