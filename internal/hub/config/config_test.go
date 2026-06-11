//go:build testing

package config_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/henrygd/beszel/internal/tests"

	"github.com/henrygd/beszel/internal/hub/config"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"
)

// Config struct for testing (copied from config package since it's not exported)
type testConfig struct {
	Systems []testSystemConfig `yaml:"systems"`
}

type testSystemConfig struct {
	Name  string   `yaml:"name"`
	Host  string   `yaml:"host"`
	Port  uint16   `yaml:"port,omitempty"`
	Users []string `yaml:"users"`
	Token string   `yaml:"token,omitempty"`
}

// Helper function to create a test system for config tests
// func createConfigTestSystem(app core.App, name, host string, port uint16, userIDs []string) (*core.Record, error) {
// 	systemCollection, err := app.FindCollectionByNameOrId("systems")
// 	if err != nil {
// 		return nil, err
// 	}

// 	system := core.NewRecord(systemCollection)
// 	system.Set("name", name)
// 	system.Set("host", host)
// 	system.Set("port", port)
// 	system.Set("users", userIDs)
// 	system.Set("status", "pending")

// 	return system, app.Save(system)
// }

// Helper function to create a fingerprint record
func createConfigTestFingerprint(app core.App, systemID, token, fingerprint string) (*core.Record, error) {
	fingerprintCollection, err := app.FindCollectionByNameOrId("fingerprints")
	if err != nil {
		return nil, err
	}

	fp := core.NewRecord(fingerprintCollection)
	fp.Set("system", systemID)
	fp.Set("token", token)
	fp.Set("fingerprint", fingerprint)

	return fp, app.Save(fp)
}

// TestConfigSyncWithTokens tests the config.SyncSystems function with various token scenarios
func TestConfigSyncWithTokens(t *testing.T) {
	testHub, err := tests.NewTestHub()
	require.NoError(t, err)
	defer testHub.Cleanup()

	// Create test user
	user, err := tests.CreateUser(testHub.App, "admin@example.com", "testtesttest")
	require.NoError(t, err)

	testCases := []struct {
		name        string
		setupFunc   func() (string, *core.Record, *core.Record) // Returns: existing token, system record, fingerprint record
		configYAML  string
		expectToken string // Expected token after sync
		description string
	}{
		{
			name: "new system with token in config",
			setupFunc: func() (string, *core.Record, *core.Record) {
				return "", nil, nil // No existing system
			},
			configYAML: `systems:
  - name: "new-server"
    host: "new.example.com"
    port: 45876
    users:
      - "admin@example.com"
    token: "explicit-token-123"`,
			expectToken: "explicit-token-123",
			description: "New system should use token from config",
		},
		{
			name: "existing system without token in config (preserve existing)",
			setupFunc: func() (string, *core.Record, *core.Record) {
				// Create existing system and fingerprint
				system, err := tests.CreateRecord(testHub.App, "systems", map[string]any{
					"name":  "preserve-server",
					"host":  "preserve.example.com",
					"port":  45876,
					"users": []string{user.Id},
				})
				require.NoError(t, err)

				fingerprint, err := createConfigTestFingerprint(testHub.App, system.Id, "preserve-token-999", "preserve-fingerprint")
				require.NoError(t, err)

				return "preserve-token-999", system, fingerprint
			},
			configYAML: `systems:
  - name: "preserve-server"
    host: "preserve.example.com"
    port: 45876
    users:
      - "admin@example.com"`,
			expectToken: "preserve-token-999",
			description: "Existing system should preserve original token when config doesn't specify one",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// Setup test data
			_, existingSystem, existingFingerprint := tc.setupFunc()

			// Write config file
			configPath := filepath.Join(testHub.DataDir(), "config.yml")
			err := os.WriteFile(configPath, []byte(tc.configYAML), 0644)
			require.NoError(t, err)

			// Create serve event and sync
			event := &core.ServeEvent{App: testHub.App}
			err = config.SyncSystems(event)
			require.NoError(t, err)

			// Parse the config to get the system name for verification
			var configData testConfig
			err = yaml.Unmarshal([]byte(tc.configYAML), &configData)
			require.NoError(t, err)
			require.Len(t, configData.Systems, 1)
			systemName := configData.Systems[0].Name

			// Find the system after sync
			systems, err := testHub.FindRecordsByFilter("systems", "name = {:name}", "", -1, 0, map[string]any{"name": systemName})
			require.NoError(t, err)
			require.Len(t, systems, 1)
			system := systems[0]

			// Find the fingerprint record
			fingerprints, err := testHub.FindRecordsByFilter("fingerprints", "system = {:system}", "", -1, 0, map[string]any{"system": system.Id})
			require.NoError(t, err)
			require.Len(t, fingerprints, 1)
			fingerprint := fingerprints[0]

			// Verify token
			actualToken := fingerprint.GetString("token")
			if tc.expectToken == "" {
				// For generated tokens, just verify it's not empty and is a valid UUID format
				assert.NotEmpty(t, actualToken, tc.description)
				assert.Len(t, actualToken, 36, "Generated token should be UUID format") // UUID length
			} else {
				assert.Equal(t, tc.expectToken, actualToken, tc.description)
			}

			// For existing systems, verify fingerprint is preserved
			if existingFingerprint != nil {
				actualFingerprint := fingerprint.GetString("fingerprint")
				expectedFingerprint := existingFingerprint.GetString("fingerprint")
				assert.Equal(t, expectedFingerprint, actualFingerprint, "Fingerprint should be preserved")
			}

			// Cleanup for next test
			if existingSystem != nil {
				testHub.Delete(existingSystem)
			}
			if existingFingerprint != nil {
				testHub.Delete(existingFingerprint)
			}
			// Clean up the new records
			testHub.Delete(system)
			testHub.Delete(fingerprint)
		})
	}
}

// TestConfigMigrationScenario tests the specific migration scenario mentioned in the discussion
func TestConfigMigrationScenario(t *testing.T) {
	testHub, err := tests.NewTestHub(t.TempDir())
	require.NoError(t, err)
	defer testHub.Cleanup()

	// Create test user
	user, err := tests.CreateUser(testHub.App, "admin@example.com", "testtesttest")
	require.NoError(t, err)

	// Simulate migration scenario: system exists with token from migration
	existingSystem, err := tests.CreateRecord(testHub.App, "systems", map[string]any{
		"name":  "migrated-server",
		"host":  "migrated.example.com",
		"port":  45876,
		"users": []string{user.Id},
	})
	require.NoError(t, err)

	migrationToken := "migration-generated-token-123"
	existingFingerprint, err := createConfigTestFingerprint(testHub.App, existingSystem.Id, migrationToken, "existing-fingerprint-from-agent")
	require.NoError(t, err)

	// User exports config BEFORE this update (so no token field in YAML)
	oldConfigYAML := `systems:
  - name: "migrated-server"
    host: "migrated.example.com"
    port: 45876
    users:
      - "admin@example.com"`

	// Write old config file and import
	configPath := filepath.Join(testHub.DataDir(), "config.yml")
	err = os.WriteFile(configPath, []byte(oldConfigYAML), 0644)
	require.NoError(t, err)

	event := &core.ServeEvent{App: testHub.App}
	err = config.SyncSystems(event)
	require.NoError(t, err)

	// Verify the original token is preserved
	updatedFingerprint, err := testHub.FindRecordById("fingerprints", existingFingerprint.Id)
	require.NoError(t, err)

	actualToken := updatedFingerprint.GetString("token")
	assert.Equal(t, migrationToken, actualToken, "Migration token should be preserved when config doesn't specify a token")

	// Verify fingerprint is also preserved
	actualFingerprint := updatedFingerprint.GetString("fingerprint")
	assert.Equal(t, "existing-fingerprint-from-agent", actualFingerprint, "Existing fingerprint should be preserved")

	// Verify system still exists and is updated correctly
	updatedSystem, err := testHub.FindRecordById("systems", existingSystem.Id)
	require.NoError(t, err)
	assert.Equal(t, "migrated-server", updatedSystem.GetString("name"))
	assert.Equal(t, "migrated.example.com", updatedSystem.GetString("host"))
}

// TestConfigSyncNoKeyCollision verifies that systems whose (name, host, port)
// fields would produce the same key under naive string concatenation are
// treated as distinct systems.
//
// Under the OLD concatenation scheme (name + host + port with no separator):
//
//	System A: name="srv" host="10.0.0.1" port=23 → "srv10.0.0.123"
//	System B: name="sr"  host="v10.0.0.1" port=23 → "srv10.0.0.123"  ← collision!
//
// With the NUL-separated key the two tuples produce different keys, so
// updating/deleting one must never affect the other.
func TestConfigSyncNoKeyCollision(t *testing.T) {
	// Helper that creates two collision-prone systems and their fingerprints.
	// Returns (testHub, user, systemA, systemB).
	setup := func(t *testing.T) (*tests.TestHub, *core.Record, *core.Record, *core.Record) {
		t.Helper()
		testHub, err := tests.NewTestHub(t.TempDir())
		require.NoError(t, err)

		user, err := tests.CreateUser(testHub.App, "admin@example.com", "testtesttest")
		require.NoError(t, err)

		// "srv" + "10.0.0.1" + "23"  ==  "sr" + "v10.0.0.1" + "23"  ==  "srv10.0.0.123"
		systemA, err := tests.CreateRecord(testHub.App, "systems", map[string]any{
			"name": "srv", "host": "10.0.0.1", "port": 23,
			"users": []string{user.Id}, "status": "up",
		})
		require.NoError(t, err)

		systemB, err := tests.CreateRecord(testHub.App, "systems", map[string]any{
			"name": "sr", "host": "v10.0.0.1", "port": 23,
			"users": []string{user.Id}, "status": "up",
		})
		require.NoError(t, err)

		_, err = createConfigTestFingerprint(testHub.App, systemA.Id, "token-aaaaaa", "fingerprint-aaaaaa")
		require.NoError(t, err)
		_, err = createConfigTestFingerprint(testHub.App, systemB.Id, "token-bbbbbb", "fingerprint-bbbbbb")
		require.NoError(t, err)

		return testHub, user, systemA, systemB
	}

	syncConfig := func(t *testing.T, testHub *tests.TestHub, yaml string) {
		t.Helper()
		configPath := filepath.Join(testHub.DataDir(), "config.yml")
		err := os.WriteFile(configPath, []byte(yaml), 0644)
		require.NoError(t, err)
		err = config.SyncSystems(&core.ServeEvent{App: testHub.App})
		require.NoError(t, err)
	}

	t.Run("both systems in config are independently updated", func(t *testing.T) {
		testHub, _, systemA, systemB := setup(t)
		defer testHub.Cleanup()

		syncConfig(t, testHub, `systems:
  - name: "srv"
    host: "10.0.0.1"
    port: 23
    users:
      - "admin@example.com"
    token: "updated-token-a"
  - name: "sr"
    host: "v10.0.0.1"
    port: 23
    users:
      - "admin@example.com"
    token: "updated-token-b"`)

		// Each system's token should be updated to its own value, not the other's.
		fpA, err := testHub.FindRecordsByFilter("fingerprints", "system = {:system}", "", -1, 0,
			map[string]any{"system": systemA.Id})
		require.NoError(t, err)
		require.Len(t, fpA, 1)
		assert.Equal(t, "updated-token-a", fpA[0].GetString("token"),
			"System A should get its own token, not System B's")

		fpB, err := testHub.FindRecordsByFilter("fingerprints", "system = {:system}", "", -1, 0,
			map[string]any{"system": systemB.Id})
		require.NoError(t, err)
		require.Len(t, fpB, 1)
		assert.Equal(t, "updated-token-b", fpB[0].GetString("token"),
			"System B should get its own token, not System A's")

		// Both systems must still exist with correct fields.
		updatedA, err := testHub.FindRecordById("systems", systemA.Id)
		require.NoError(t, err)
		assert.Equal(t, "srv", updatedA.GetString("name"))
		assert.Equal(t, "10.0.0.1", updatedA.GetString("host"))

		updatedB, err := testHub.FindRecordById("systems", systemB.Id)
		require.NoError(t, err)
		assert.Equal(t, "sr", updatedB.GetString("name"))
		assert.Equal(t, "v10.0.0.1", updatedB.GetString("host"))

		// Exactly two systems — no duplicates created by collision.
		allSystems, err := testHub.FindAllRecords("systems", dbx.NewExp("id != ''"))
		require.NoError(t, err)
		assert.Len(t, allSystems, 2, "Exactly two systems should exist — no duplicates from collision")
	})

	t.Run("update one and delete the other without cross-contamination", func(t *testing.T) {
		testHub, _, systemA, systemB := setup(t)
		defer testHub.Cleanup()

		// Only System A in config → A gets updated, B gets deleted.
		// Under old code the collision could cause B to be updated instead of A.
		syncConfig(t, testHub, `systems:
  - name: "srv"
    host: "10.0.0.1"
    port: 23
    users:
      - "admin@example.com"
    token: "new-token-for-a"`)

		// System A should exist with updated token.
		updatedA, err := testHub.FindRecordById("systems", systemA.Id)
		require.NoError(t, err, "System A must still exist (it's in the config)")
		assert.Equal(t, "srv", updatedA.GetString("name"))

		fpA, err := testHub.FindRecordsByFilter("fingerprints", "system = {:system}", "", -1, 0,
			map[string]any{"system": systemA.Id})
		require.NoError(t, err)
		require.Len(t, fpA, 1)
		assert.Equal(t, "new-token-for-a", fpA[0].GetString("token"),
			"System A token should be updated to the config value")

		// System B should be deleted (not in config) — this is correct behavior.
		_, err = testHub.FindRecordById("systems", systemB.Id)
		assert.Error(t, err, "System B should be deleted because it is absent from the config")

		// Exactly one system should remain.
		allSystems, err := testHub.FindAllRecords("systems", dbx.NewExp("id != ''"))
		require.NoError(t, err)
		assert.Len(t, allSystems, 1, "Exactly one system should remain")
		assert.Equal(t, "srv", allSystems[0].GetString("name"),
			"The surviving system must be A (srv), not B (sr)")
	})

	t.Run("different port only is still a distinct system", func(t *testing.T) {
		testHub, user, _, _ := setup(t)
		defer testHub.Cleanup()

		// Add a third system that differs only by port from system A.
		systemC, err := tests.CreateRecord(testHub.App, "systems", map[string]any{
			"name": "srv", "host": "10.0.0.1", "port": 2222,
			"users": []string{user.Id}, "status": "pending",
		})
		require.NoError(t, err)
		_, err = createConfigTestFingerprint(testHub.App, systemC.Id, "token-cccccc", "fingerprint-cccccc")
		require.NoError(t, err)

		syncConfig(t, testHub, `systems:
  - name: "srv"
    host: "10.0.0.1"
    port: 23
    users:
      - "admin@example.com"
  - name: "sr"
    host: "v10.0.0.1"
    port: 23
    users:
      - "admin@example.com"
  - name: "srv"
    host: "10.0.0.1"
    port: 2222
    users:
      - "admin@example.com"
    token: "token-for-c-only"`)

		// System C should keep its own identity and get its token updated.
		fpC, err := testHub.FindRecordsByFilter("fingerprints", "system = {:system}", "", -1, 0,
			map[string]any{"system": systemC.Id})
		require.NoError(t, err)
		require.Len(t, fpC, 1)
		assert.Equal(t, "token-for-c-only", fpC[0].GetString("token"),
			"System C (different port) must be independently matched")

		allSystems, err := testHub.FindAllRecords("systems", dbx.NewExp("id != ''"))
		require.NoError(t, err)
		assert.Len(t, allSystems, 3, "All three systems should survive")
	})
}
