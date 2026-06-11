package fs_test

import (
	"context"
	"encoding/json"
	"sync"
	"testing"
	"time"

	"github.com/fastschema/fastschema/expr"
	"github.com/fastschema/fastschema/fs"
	"github.com/fastschema/fastschema/pkg/utils"
	"github.com/stretchr/testify/assert"
)

func TestPermissionTypeString(t *testing.T) {
	tests := []struct {
		name     string
		pt       fs.PermissionType
		expected string
	}{
		{
			name:     "Invalid",
			pt:       fs.PermissionTypeInvalid,
			expected: "invalid",
		},
		{
			name:     "Allow",
			pt:       fs.PermissionTypeAllow,
			expected: "allow",
		},
		{
			name:     "Deny",
			pt:       fs.PermissionTypeDeny,
			expected: "deny",
		},
		{
			name:     "Unknown",
			pt:       fs.PermissionType(99),
			expected: "invalid",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := tt.pt.String()
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestPermissionTypeMarshalJSON(t *testing.T) {
	tests := []struct {
		name     string
		pt       fs.PermissionType
		expected string
	}{
		{
			name:     "Invalid",
			pt:       fs.PermissionTypeInvalid,
			expected: `"invalid"`,
		},
		{
			name:     "Allow",
			pt:       fs.PermissionTypeAllow,
			expected: `"allow"`,
		},
		{
			name:     "Deny",
			pt:       fs.PermissionTypeDeny,
			expected: `"deny"`,
		},
		{
			name:     "Unknown",
			pt:       fs.PermissionType(99),
			expected: `"invalid"`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := json.Marshal(tt.pt)
			assert.NoError(t, err)
			assert.Equal(t, tt.expected, string(result))
		})
	}
}

func TestPermissionTypeUnmarshalJSON(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected fs.PermissionType
	}{
		{
			name:     "Invalid",
			input:    `"invalid"`,
			expected: fs.PermissionTypeInvalid,
		},
		{
			name:     "Allow",
			input:    `"allow"`,
			expected: fs.PermissionTypeAllow,
		},
		{
			name:     "Deny",
			input:    `"deny"`,
			expected: fs.PermissionTypeDeny,
		},
		{
			name:     "Unknown",
			input:    `"unknown"`,
			expected: fs.PermissionTypeInvalid,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var result fs.PermissionType
			err := json.Unmarshal([]byte(tt.input), &result)
			assert.NoError(t, err)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestPermissionTypeUnmarshalJSONError(t *testing.T) {
	var result *fs.PermissionType
	err := result.UnmarshalJSON([]byte(`"invalid`))
	assert.Error(t, err)
}

func TestPermissionTypeValid(t *testing.T) {
	tests := []struct {
		name     string
		pt       fs.PermissionType
		expected bool
	}{
		{
			name:     "Invalid",
			pt:       fs.PermissionTypeInvalid,
			expected: false,
		},
		{
			name:     "Allow",
			pt:       fs.PermissionTypeAllow,
			expected: true,
		},
		{
			name:     "Deny",
			pt:       fs.PermissionTypeDeny,
			expected: true,
		},
		{
			name:     "Unknown",
			pt:       fs.PermissionType(99),
			expected: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := tt.pt.Valid()
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestPermissionTypeValues(t *testing.T) {
	expected := []string{"allow", "deny"}
	result := fs.PermissionTypeValues()
	assert.Equal(t, expected, result)
}

func TestGetPermissionTypeFromName(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected fs.PermissionType
	}{
		{
			name:     "Invalid",
			input:    "invalid",
			expected: fs.PermissionTypeInvalid,
		},
		{
			name:     "Allow",
			input:    "allow",
			expected: fs.PermissionTypeAllow,
		},
		{
			name:     "Deny",
			input:    "deny",
			expected: fs.PermissionTypeDeny,
		},
		{
			name:     "Unknown",
			input:    "unknown",
			expected: fs.PermissionTypeInvalid,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := fs.GetPermissionTypeFromName(tt.input)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestPermission(t *testing.T) {
	createdAt := time.Now()
	updatedAt := time.Now()
	deletedAt := time.Now()

	p := fs.Permission{
		ID:        1,
		RoleID:    2,
		Resource:  "resource",
		Value:     "value",
		Role:      &fs.Role{Name: "role"},
		CreatedAt: &createdAt,
		UpdatedAt: &updatedAt,
		DeletedAt: &deletedAt,
	}

	assert.Equal(t, 1, p.ID)
	assert.Equal(t, uint64(2), p.RoleID)
	assert.Equal(t, "resource", p.Resource)
	assert.Equal(t, "value", p.Value)
	assert.Equal(t, &fs.Role{Name: "role"}, p.Role)
	assert.Equal(t, &createdAt, p.CreatedAt)
	assert.Equal(t, &updatedAt, p.UpdatedAt)
	assert.Equal(t, &deletedAt, p.DeletedAt)
}

func TestPermissionIsAllowedDenied(t *testing.T) {
	tests := []struct {
		name          string
		permission    fs.Permission
		expectAllowed bool
		expectDenied  bool
	}{
		{
			name: "Allowed",
			permission: fs.Permission{
				Value: fs.PermissionTypeAllow.String(),
			},
			expectAllowed: true,
			expectDenied:  false,
		},
		{
			name: "Denied",
			permission: fs.Permission{
				Value: fs.PermissionTypeDeny.String(),
			},
			expectAllowed: false,
			expectDenied:  true,
		},
		{
			name: "Empty",
			permission: fs.Permission{
				Value: "",
			},
			expectAllowed: false,
			expectDenied:  true,
		},
		{
			name: "Invalid",
			permission: fs.Permission{
				Value: "invalid",
			},
			expectAllowed: false,
			expectDenied:  false,
		},
	}

	for i := range tests {
		tt := &tests[i]
		t.Run(tt.name, func(t *testing.T) {
			allowed := tt.permission.IsAllowed()
			denied := tt.permission.IsDenied()
			assert.Equal(t, tt.expectAllowed, allowed)
			assert.Equal(t, tt.expectDenied, denied)
		})
	}
}
func TestPermissionCompile(t *testing.T) {
	tests := []struct {
		name        string
		permission  fs.Permission
		expectError bool
	}{
		{
			name: "EmptyValue",
			permission: fs.Permission{
				Value: "",
			},
			expectError: false,
		},
		{
			name: "AllowValue",
			permission: fs.Permission{
				Value: "allow",
			},
			expectError: false,
		},
		{
			name: "DenyValue",
			permission: fs.Permission{
				Value: "deny",
			},
			expectError: false,
		},
		{
			name: "ValidExpression",
			permission: fs.Permission{
				Value: "1 > 0",
			},
			expectError: false,
		},
		{
			name: "InvalidExpression",
			permission: fs.Permission{
				Value: "1 > ",
			},
			expectError: true,
		},
		{
			name: "InvalidResult",
			permission: fs.Permission{
				Value: "'invalid'",
			},
			expectError: true,
		},
	}

	for i := range tests {
		tt := &tests[i]
		t.Run(tt.name, func(t *testing.T) {
			err := tt.permission.Compile()
			if tt.expectError {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
			}
		})
	}
}

func TestCheck(t *testing.T) {
	ctx := context.Background()

	// Permission is allowed
	{
		p := &fs.Permission{Value: "allow"}
		err := p.Check(ctx, expr.Config{})
		assert.NoError(t, err)
	}

	// Permission is denied
	{
		err := (&fs.Permission{Value: "deny"}).Check(ctx, expr.Config{})
		assert.Error(t, err)
		err = (&fs.Permission{Value: ""}).Check(ctx, expr.Config{})
		assert.Error(t, err)
	}

	// Expression permission that was not pre-compiled is compiled lazily.
	// A valid expression must be checked safely instead of returning an
	// internal server error.
	{
		p := &fs.Permission{Value: "true"}
		assert.NoError(t, p.Check(ctx, expr.Config{}))
		// Lazy compilation must populate the rule program for reuse.
		assert.NotNil(t, p.RuleProgram)
	}

	// An invalid expression that was not pre-compiled still returns an error.
	{
		err := (&fs.Permission{Value: "1 > "}).Check(ctx, expr.Config{})
		assert.Error(t, err)
	}

	// A valid expression evaluating to false is denied (also lazily compiled).
	{
		err := (&fs.Permission{Value: "1 < 0"}).Check(ctx, expr.Config{})
		assert.Error(t, err)
	}

	// Permission run error
	{
		program := "$context.Get(\"invalid\") > 0"
		compiled := utils.Must(expr.Compile[*fs.Permission, bool](program))
		p := &fs.Permission{Value: program, RuleProgram: compiled}
		assert.Error(t, p.Check(ctx, expr.Config{}))
	}

	// Permission value error
	{
		ctx = context.WithValue(ctx, "check", "nonbool")
		program := "$context.Value(\"check\")"
		compiled := utils.Must(expr.Compile[*fs.Permission, bool](program))
		p := &fs.Permission{Value: program, RuleProgram: compiled}
		assert.Error(t, p.Check(ctx, expr.Config{}))
	}

	// Permission is denied
	{
		program := "1 < 0"
		compiled := utils.Must(expr.Compile[*fs.Permission, bool](program))
		p := &fs.Permission{Value: program, RuleProgram: compiled}
		assert.Error(t, p.Check(ctx, expr.Config{}))
	}

	// Permission is allowed
	{
		program := "1 > 0"
		compiled := utils.Must(expr.Compile[*fs.Permission, bool](program))
		p := &fs.Permission{Value: program, RuleProgram: compiled}
		assert.NoError(t, p.Check(ctx, expr.Config{}))
	}
}

// TestCheckLazyCompileConcurrent verifies that many concurrent checks of a
// single, not-pre-compiled expression permission (as happens for hot-reloaded
// permissions under load) all succeed and compile the rule program safely.
// Run with -race to detect data races on RuleProgram.
func TestCheckLazyCompileConcurrent(t *testing.T) {
	ctx := context.Background()
	p := &fs.Permission{Value: "1 > 0"}

	const goroutines = 50
	var wg sync.WaitGroup
	wg.Add(goroutines)
	for i := 0; i < goroutines; i++ {
		go func() {
			defer wg.Done()
			assert.NoError(t, p.Check(ctx, expr.Config{}))
		}()
	}
	wg.Wait()

	// The lazy compilation must have populated the rule program exactly once.
	assert.NotNil(t, p.RuleProgram)
}

// TestCheckConcurrentWithCompile simulates hot-reload (Compile) racing with
// authorization (Check) on the same permission. Neither must panic or trip the
// race detector, and once settled the permission must still check successfully.
func TestCheckConcurrentWithCompile(t *testing.T) {
	ctx := context.Background()
	p := &fs.Permission{Value: "1 > 0"}

	const goroutines = 50
	var wg sync.WaitGroup
	wg.Add(goroutines * 2)
	for i := 0; i < goroutines; i++ {
		go func() {
			defer wg.Done()
			_ = p.Compile()
		}()
		go func() {
			defer wg.Done()
			_ = p.Check(ctx, expr.Config{})
		}()
	}
	wg.Wait()

	assert.NoError(t, p.Check(ctx, expr.Config{}))
}

// TestCheckConcurrentInvalid ensures an invalid, not-pre-compiled expression
// consistently returns an error under concurrent checks (never a panic, never
// an internal-server-error masking the compile failure) and never leaves a
// partially-compiled program behind.
func TestCheckConcurrentInvalid(t *testing.T) {
	ctx := context.Background()
	p := &fs.Permission{Value: "1 > "}

	const goroutines = 50
	var wg sync.WaitGroup
	wg.Add(goroutines)
	for i := 0; i < goroutines; i++ {
		go func() {
			defer wg.Done()
			assert.Error(t, p.Check(ctx, expr.Config{}))
		}()
	}
	wg.Wait()

	assert.Nil(t, p.RuleProgram)
}

// TestCheckRepeated verifies repeated checks of the same permission are
// idempotent: the first call compiles the rule lazily, subsequent calls reuse
// the same compiled program, and invalid expressions stay errors forever.
func TestCheckRepeated(t *testing.T) {
	ctx := context.Background()

	p := &fs.Permission{Value: "1 > 0"}
	assert.Nil(t, p.RuleProgram)

	for i := 0; i < 5; i++ {
		assert.NoError(t, p.Check(ctx, expr.Config{}))
	}
	compiled := p.RuleProgram
	assert.NotNil(t, compiled)

	// Further checks must reuse the same program instead of recompiling.
	assert.NoError(t, p.Check(ctx, expr.Config{}))
	assert.Same(t, compiled, p.RuleProgram)

	// An invalid expression checked repeatedly stays an error and never
	// populates a program.
	bad := &fs.Permission{Value: "1 > "}
	for i := 0; i < 5; i++ {
		assert.Error(t, bad.Check(ctx, expr.Config{}))
		assert.Nil(t, bad.RuleProgram)
	}
}
