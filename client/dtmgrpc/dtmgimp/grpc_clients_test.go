package dtmgimp

import (
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestGetGrpcServiceConfig_NoConfig(t *testing.T) {
	// Save and restore state
	origGetter := GrpcServiceConfigGetter
	origEnv := os.Getenv("GRPC_SERVICE_CONFIG")
	defer func() {
		GrpcServiceConfigGetter = origGetter
		os.Setenv("GRPC_SERVICE_CONFIG", origEnv)
	}()

	GrpcServiceConfigGetter = nil
	os.Unsetenv("GRPC_SERVICE_CONFIG")

	config, hasConfig, err := getGrpcServiceConfig()
	assert.NoError(t, err)
	assert.False(t, hasConfig)
	assert.Equal(t, "", config)
}

func TestGetGrpcServiceConfig_GetterValid(t *testing.T) {
	origGetter := GrpcServiceConfigGetter
	origEnv := os.Getenv("GRPC_SERVICE_CONFIG")
	defer func() {
		GrpcServiceConfigGetter = origGetter
		os.Setenv("GRPC_SERVICE_CONFIG", origEnv)
	}()

	validCfg := `{"loadBalancingConfig": [{"round_robin":{}}]}`
	GrpcServiceConfigGetter = func() string { return validCfg }
	os.Unsetenv("GRPC_SERVICE_CONFIG")

	config, hasConfig, err := getGrpcServiceConfig()
	assert.NoError(t, err)
	assert.True(t, hasConfig)
	assert.Equal(t, validCfg, config)
}

func TestGetGrpcServiceConfig_GetterInvalidJSON(t *testing.T) {
	origGetter := GrpcServiceConfigGetter
	origEnv := os.Getenv("GRPC_SERVICE_CONFIG")
	defer func() {
		GrpcServiceConfigGetter = origGetter
		os.Setenv("GRPC_SERVICE_CONFIG", origEnv)
	}()

	GrpcServiceConfigGetter = func() string { return "not-valid-json" }
	os.Unsetenv("GRPC_SERVICE_CONFIG")

	config, hasConfig, err := getGrpcServiceConfig()
	assert.Error(t, err)
	assert.False(t, hasConfig)
	assert.Equal(t, "", config)
	assert.Contains(t, err.Error(), "GrpcServiceConfigGetter returned invalid JSON")
}

func TestGetGrpcServiceConfig_GetterEmptyFallsToEnv(t *testing.T) {
	origGetter := GrpcServiceConfigGetter
	origEnv := os.Getenv("GRPC_SERVICE_CONFIG")
	defer func() {
		GrpcServiceConfigGetter = origGetter
		os.Setenv("GRPC_SERVICE_CONFIG", origEnv)
	}()

	validCfg := `{"methodConfig":[]}`
	GrpcServiceConfigGetter = func() string { return "" }
	os.Setenv("GRPC_SERVICE_CONFIG", validCfg)

	config, hasConfig, err := getGrpcServiceConfig()
	assert.NoError(t, err)
	assert.True(t, hasConfig)
	assert.Equal(t, validCfg, config)
}

func TestGetGrpcServiceConfig_EnvValid(t *testing.T) {
	origGetter := GrpcServiceConfigGetter
	origEnv := os.Getenv("GRPC_SERVICE_CONFIG")
	defer func() {
		GrpcServiceConfigGetter = origGetter
		os.Setenv("GRPC_SERVICE_CONFIG", origEnv)
	}()

	GrpcServiceConfigGetter = nil
	os.Setenv("GRPC_SERVICE_CONFIG", `{"loadBalancingConfig": [{"pick_first":{}}]}`)

	config, hasConfig, err := getGrpcServiceConfig()
	assert.NoError(t, err)
	assert.True(t, hasConfig)
	assert.Contains(t, config, "pick_first")
}

func TestGetGrpcServiceConfig_EnvInvalidJSON(t *testing.T) {
	origGetter := GrpcServiceConfigGetter
	origEnv := os.Getenv("GRPC_SERVICE_CONFIG")
	defer func() {
		GrpcServiceConfigGetter = origGetter
		os.Setenv("GRPC_SERVICE_CONFIG", origEnv)
	}()

	GrpcServiceConfigGetter = nil
	os.Setenv("GRPC_SERVICE_CONFIG", "{bad json")

	config, hasConfig, err := getGrpcServiceConfig()
	assert.Error(t, err)
	assert.False(t, hasConfig)
	assert.Equal(t, "", config)
	assert.Contains(t, err.Error(), "GRPC_SERVICE_CONFIG env var contains invalid JSON")
}

func TestGetGrpcServiceConfig_CustomServiceConfig(t *testing.T) {
	origGetter := GrpcServiceConfigGetter
	origEnv := os.Getenv("GRPC_SERVICE_CONFIG")
	defer func() {
		GrpcServiceConfigGetter = origGetter
		os.Setenv("GRPC_SERVICE_CONFIG", origEnv)
	}()

	// Custom service config with retry policy
	customCfg := `{"methodConfig":[{"name":[{"service":"foo.Bar"}],"waitForReady":true}]}`
	GrpcServiceConfigGetter = func() string { return customCfg }
	os.Unsetenv("GRPC_SERVICE_CONFIG")

	config, hasConfig, err := getGrpcServiceConfig()
	assert.NoError(t, err)
	assert.True(t, hasConfig)
	assert.Equal(t, customCfg, config)
}
