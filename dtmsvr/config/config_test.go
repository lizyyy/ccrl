package config

import (
	"errors"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestLoadFromEnv(t *testing.T) {
	assert.Equal(t, "MICRO_SERVICE_DRIVER", toUnderscoreUpper("MicroService_Driver"))

	ms := MicroService{}
	os.Setenv("T_DRIVER", "d1")
	loadFromEnv("T", &ms)
	assert.Equal(t, "d1", ms.Driver)
}

func TestLoadFromEnvStringUnset(t *testing.T) {
	// When env var is NOT set, the default tag value should be used
	os.Unsetenv("T_DRIVER")
	ms := MicroService{}
	loadFromEnv("T", &ms)
	assert.Equal(t, "default", ms.Driver) // MicroService.Driver has default:"default"

	// When env var is NOT set and there is no default tag, the field stays empty
	os.Unsetenv("T_TARGET")
	ms2 := MicroService{}
	loadFromEnv("T", &ms2)
	assert.Equal(t, "", ms2.Target) // MicroService.Target has no default tag
}

func TestLoadFromEnvStringEmpty(t *testing.T) {
	// KEY BUG FIX: explicitly setting an env var to "" should clear the field,
	// NOT fall back to the default value
	os.Setenv("T_DRIVER", "")
	t.Cleanup(func() { os.Unsetenv("T_DRIVER") })
	ms := MicroService{}
	loadFromEnv("T", &ms)
	assert.Equal(t, "", ms.Driver, "empty env var should override default to empty string")
}

func TestLoadFromEnvStringSet(t *testing.T) {
	os.Setenv("T_DRIVER", "mydriver")
	t.Cleanup(func() { os.Unsetenv("T_DRIVER") })
	ms := MicroService{}
	loadFromEnv("T", &ms)
	assert.Equal(t, "mydriver", ms.Driver)
}

func TestLoadFromEnvInt64Unset(t *testing.T) {
	// When env var is NOT set, the default tag value should be used
	os.Unsetenv("T_ROTATION_ENABLE")
	log := Log{}
	loadFromEnv("T", &log)
	assert.Equal(t, int64(0), log.RotationEnable) // Log.RotationEnable has default:"0"
}

func TestLoadFromEnvInt64Empty(t *testing.T) {
	// Setting env var to "" for an int64 field should NOT panic
	// and should result in 0 (the zero value)
	os.Setenv("T_ROTATION_ENABLE", "")
	t.Cleanup(func() { os.Unsetenv("T_ROTATION_ENABLE") })
	log := Log{}
	loadFromEnv("T", &log)
	assert.Equal(t, int64(0), log.RotationEnable, "empty env var for int64 should yield 0")
}

func TestLoadFromEnvInt64Set(t *testing.T) {
	os.Setenv("T_ROTATION_ENABLE", "42")
	t.Cleanup(func() { os.Unsetenv("T_ROTATION_ENABLE") })
	log := Log{}
	loadFromEnv("T", &log)
	assert.Equal(t, int64(42), log.RotationEnable)
}

func TestLoadFromEnvInt64Invalid(t *testing.T) {
	// Non-numeric value should NOT panic; should fall back to the default
	os.Setenv("T_ROTATION_ENABLE", "not_a_number")
	t.Cleanup(func() { os.Unsetenv("T_ROTATION_ENABLE") })
	log := Log{}
	loadFromEnv("T", &log)
	assert.Equal(t, int64(0), log.RotationEnable,
		"invalid int64 env value should fall back to default (0)")
}

func TestLoadFromEnvInt64InvalidNonZeroDefault(t *testing.T) {
	// For a field with a non-zero default, invalid env should fall back to that default
	os.Setenv("T_MAX_OPEN_CONNS", "garbage")
	t.Cleanup(func() { os.Unsetenv("T_MAX_OPEN_CONNS") })
	store := Store{}
	loadFromEnv("T", &store)
	assert.Equal(t, int64(500), store.MaxOpenConns,
		"invalid int64 env value should fall back to struct tag default (500)")
}

func TestLoadConfig(t *testing.T) {
	MustLoadConfig("../../conf.sample.yml")

	//assert default value
	assert.Equal(t, int64(1), Config.UpdateBranchSync)
}
func TestCheckConfig(t *testing.T) {
	conf := Config
	conf.RetryInterval = 1
	retryIntervalErr := checkConfig(&conf)
	retryIntervalExpect := errors.New("RetryInterval should not be less than 10")
	assert.Equal(t, retryIntervalErr, retryIntervalExpect)

	conf.RetryInterval = 10
	conf.TimeoutToFail = 5
	timeoutToFailErr := checkConfig(&conf)
	timeoutToFailExpect := errors.New("TimeoutToFail should not be less than RetryInterval")
	assert.Equal(t, timeoutToFailErr, timeoutToFailExpect)

	conf.TimeoutToFail = 20
	driverErr := checkConfig(&conf)
	assert.Equal(t, driverErr, nil)

	conf.Store = Store{Driver: Mysql}
	hostErr := checkConfig(&conf)
	hostExpect := errors.New("Db host not valid ")
	assert.Equal(t, hostErr, hostExpect)

	conf.Store = Store{Driver: Mysql, Host: "127.0.0.1"}
	portErr := checkConfig(&conf)
	portExpect := errors.New("Db port not valid ")
	assert.Equal(t, portErr, portExpect)

	conf.Store = Store{Driver: Mysql, Host: "127.0.0.1", Port: 8686}
	userErr := checkConfig(&conf)
	userExpect := errors.New("Db user not valid ")
	assert.Equal(t, userErr, userExpect)

	conf.Store = Store{Driver: Postgres, Host: "127.0.0.1", Port: 8686, User: "postgres", Schema: ""}
	schemaErr := checkConfig(&conf)
	schemaExpect := errors.New("Postgres schema not valid")
	assert.Equal(t, schemaErr, schemaExpect)

	conf.Store = Store{Driver: Redis, Host: "", Port: 8686}
	assert.Equal(t, errors.New("Redis host not valid"), checkConfig(&conf))

	conf.Store = Store{Driver: Redis, Host: "127.0.0.1", Port: 0}
	assert.Equal(t, errors.New("Redis port not valid"), checkConfig(&conf))

}

func TestConfig(t *testing.T) {
	testConfigStringField(&Config.Store.Driver, "", t)
	testConfigStringField(&Config.Store.User, "", t)
	testConfigIntField(&Config.RetryInterval, 9, t)
	testConfigIntField(&Config.TimeoutToFail, 9, t)
}

func testConfigStringField(fd *string, val string, t *testing.T) {
	old := *fd
	*fd = val
	str := checkConfig(&Config)
	assert.NotEqual(t, "", str)
	*fd = old
}

func testConfigIntField(fd *int64, val int64, t *testing.T) {
	old := *fd
	*fd = val
	str := checkConfig(&Config)
	assert.NotEqual(t, "", str)
	*fd = old
}
