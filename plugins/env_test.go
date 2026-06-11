package plugins_test

import (
	"net/http/httptest"
	"testing"

	"github.com/fastschema/fastschema/logger"
	"github.com/fastschema/fastschema/pkg/restfulresolver"
	"github.com/fastschema/fastschema/pkg/utils"
	"github.com/stretchr/testify/assert"
)

const pluginContentEnv = `
const Init = (plugin) => {
	const invalidResource = plugin.resources.Find('invalid')
	if (invalidResource !== null) {
		throw new Error('Expected invalidResource to be null');
	}

	plugin.resources
		.Find('api')
    .Group('plugin')
    .Add(syncResource, { get: '/sync', public: true })
    .Add(syncResourceError, { get: '/sync-error', public: true })
    .Add(asyncResource, { get: '/async', public: true })
    .Add(asyncResourceError, { get: '/async-error', public: true })
    .Add(asyncResourceErrorThrow, { get: '/async-error-throw', public: true })
    .Add(dbquery, { get: '/db', public: true });
};

const syncResource = () => {
	return { message: 'Hello from syncResource' };
}

const syncResourceError = () => {
	throw new Error('This is a test error from syncResourceError');
}

const asyncResource = async () => {
	return new Promise((resolve) => {
		setTimeout(() => {
			resolve({ message: 'Hello from asyncResource' });
		}, 100);
	});
};

const asyncResourceError = async () => {
	return new Promise((_, reject) => {
		setTimeout(() => {
			reject(new Error('This is a test error from asyncResourceError'));
		}, 100);
	});
};

const asyncResourceErrorThrow = async () => {
	throw new Error('This is a test error from asyncResourceErrorThrow');
};

const dbquery = (ctx) => {
	const tx = $db().Tx(ctx);

	// Create role with executing raw SQL
	const createdRole1 = tx.Exec(
		ctx,
		'INSERT INTO roles (name) VALUES (?)',
		['testrole1'],
	);
	const createdRole1Id = createdRole1.LastInsertId();

	// Query role with executing raw SQL
	const queriedRoles = tx.Query(
		ctx,
		'SELECT * FROM roles WHERE id = ?',
		[createdRole1Id],
	);

	// Create builder with invalid schema
	try {
		tx.Builder('invalid_schema').Where({ id: 1 }).Get(ctx);
	} catch (error) {
		console.log('Expected error for invalid schema:', error.message);
	}

	// Invalid where clause
	try {
		tx.Builder('role').Where({ invalid_field: 1 }).Get(ctx);
	} catch (error) {
		console.log('Expected error for invalid where clause:', error.message);
	}	

	// Create role
	const createdRole2 = tx.Create(ctx, 'role', { name: 'testrole2' });

	// Create role with builder
	const createdRole3 = tx.Builder('role').Create(ctx, { name: 'testrole3' });

	// Builder methods
	const builder = tx.Builder('role')
		.Where({
			id: {
				$gt: 1, // id > 1
			}
		})
		.Limit(1)
		.Offset(1)
		.Select(['id', 'name', 'created_at']);
	const filteredRoles = builder.Get(ctx);
	const filteredRoleCount = builder.Count(ctx);
	const firstFilteredRole = builder.First(ctx);

	// Query only one role
	const onlyRole = tx.Builder('role').Where({ id: createdRole2.Get('id') }).Only(ctx);

	// Update via builder
	tx.Builder('role').Where({ id: createdRole3.Get('id') }).Update(ctx, { name: 'updatedrole3' });

	// Delete via builder
	tx.Builder('role').Where({ id: createdRole1Id }).Delete(ctx);

	// Verify update and delete
	const updatedRole3 = tx.Builder('role').Where({ id: createdRole3.Get('id') }).Only(ctx);
	try {
		tx.Builder('role').Where({ id: createdRole1Id }).Only(ctx);
	} catch (error) {
		console.log('Expected error for deleted role:', error.message);
	}

	// Query role
	const roles = tx.Builder('role').Where({ id: 2 }).Get(ctx);

	tx.Commit();

	// Another transaction to test rollback
	const tx2 = $db().Tx(ctx);
	const roleToDelete = tx2.Builder('role').Where({ id: createdRole2.Get('id') }).Only(ctx);
	tx2.Builder('role').Where({ id: roleToDelete.Get('id') }).Delete(ctx);
	tx2.Rollback();

	// Verify rollback
	const rolledBackRole = $db().Builder('role').Where({ id: createdRole2.Get('id') }).Only(ctx);
	if (rolledBackRole.Get('id') !== createdRole2.Get('id')) {
		throw new Error('Rollback failed: role was deleted');
	}

	// Create transaction error
	try {
		$db().Close();
		const tx3 = $db().Tx(ctx);
	} catch (error) {
		console.log('Expected error for transaction on closed DB:', error.message);
	}

	return {
		queriedRoles: queriedRoles.map(r => r.ToMap()),
		createdRole2: createdRole2.ToMap(),
		createdRole3: createdRole3.ToMap(),
		filteredRoles: filteredRoles.map(r => r.ToMap()),
		filteredRoleCount,
		firstFilteredRole: firstFilteredRole.ToMap(),
		onlyRole: onlyRole.ToMap(),
		updatedRole3: updatedRole3.ToMap(),
		roles: roles.map(r => r.ToMap()),
	};
}

export default {
	Init,
	syncResource,
	syncResourceError,
	asyncResource,
	asyncResourceError,
	asyncResourceErrorThrow,
	dbquery,
};
`

const pluginContentTx = `
const Init = (plugin) => {
	plugin.resources
		.Find('api')
		.Group('plugin')
		.Add(txCommitRollback, { get: '/tx-commit-rollback', public: true });
};

const txCommitRollback = (ctx) => {
	// ── 1. Calling Commit / Rollback on the parent DB must error ──
	const parentDB = $db();

	let commitErr = null;
	try {
		parentDB.Commit();
	} catch (e) {
		commitErr = e.message;
	}
	if (commitErr === null) {
		throw new Error('expected Commit on parent DB to return an error, got nil');
	}

	let rollbackErr = null;
	try {
		parentDB.Rollback();
	} catch (e) {
		rollbackErr = e.message;
	}
	if (rollbackErr === null) {
		throw new Error('expected Rollback on parent DB to return an error, got nil');
	}

	// ── 2. Commit: data must be visible from a fresh parent query ──
	const txCommit = $db().Tx(ctx);
	txCommit.Exec(ctx, 'INSERT INTO roles (name) VALUES (?)', ['commit_role']);
	txCommit.Commit();

	const afterCommit = $db().Builder('role').Where({ name: 'commit_role' }).First(ctx);
	if (afterCommit === null || afterCommit.Get('name') !== 'commit_role') {
		throw new Error('committed row not visible from parent DB');
	}

	// ── 3. Rollback: data must NOT be visible from a fresh parent query ──
	const txRollback = $db().Tx(ctx);
	txRollback.Exec(ctx, 'INSERT INTO roles (name) VALUES (?)', ['rollback_role']);
	txRollback.Rollback();

	let foundAfterRollback = null;
	try {
		foundAfterRollback = $db().Builder('role').Where({ name: 'rollback_role' }).Only(ctx);
	} catch (_) {
		// Only() throws when no row is found – expected
	}
	if (foundAfterRollback !== null) {
		throw new Error('rolled-back row is still visible from parent DB');
	}

	// ── 4. Double commit must error (tx already finalised) ──
	const txDouble = $db().Tx(ctx);
	txDouble.Exec(ctx, 'INSERT INTO roles (name) VALUES (?)', ['double_commit']);
	txDouble.Commit();

	let doubleCommitErr = null;
	try {
		txDouble.Commit();
	} catch (e) {
		doubleCommitErr = e.message;
	}
	if (doubleCommitErr === null) {
		throw new Error('expected second Commit on the same tx to return an error, got nil');
	}

	// ── 5. Double rollback must error (tx already finalised) ──
	const txDoubleRb = $db().Tx(ctx);
	txDoubleRb.Exec(ctx, 'INSERT INTO roles (name) VALUES (?)', ['double_rb']);
	txDoubleRb.Rollback();

	let doubleRbErr = null;
	try {
		txDoubleRb.Rollback();
	} catch (e) {
		doubleRbErr = e.message;
	}
	if (doubleRbErr === null) {
		throw new Error('expected second Rollback on the same tx to return an error, got nil');
	}

	return {
		commit_on_parent_err: commitErr,
		rollback_on_parent_err: rollbackErr,
		commit_ok: true,
		rollback_ok: true,
		double_commit_err: doubleCommitErr !== null,
		double_rollback_err: doubleRbErr !== null,
	};
};

export default { Init, txCommitRollback };
`

func TestPluginTransactionCommitAndRollback(t *testing.T) {
	app, plugin, _ := createPlugin(t, pluginContentTx, nil)
	assert.NoError(t, plugin.Init())

	server := restfulresolver.NewRestfulResolver(&restfulresolver.ResolverConfig{
		ResourceManager: app.Resources(),
		Logger:          logger.CreateMockLogger(true),
	}).Server()

	req := httptest.NewRequest("GET", "/api/plugin/tx-commit-rollback", nil)
	resp := utils.Must(server.Test(req))
	defer func() { assert.NoError(t, resp.Body.Close()) }()

	body := utils.Must(utils.ReadCloserToString(resp.Body))
	assert.Equal(t, 200, resp.StatusCode, "response body: %s", body)
	assert.Contains(t, body, `"commit_ok":true`)
	assert.Contains(t, body, `"rollback_ok":true`)
	assert.Contains(t, body, `"double_commit_err":true`)
	assert.Contains(t, body, `"double_rollback_err":true`)
}

func TestPluginEnv(t *testing.T) {
	app, plugin, _ := createPlugin(t, pluginContentEnv, nil)
	assert.NoError(t, plugin.Init())

	resources := app.Resources()
	server := restfulresolver.NewRestfulResolver(&restfulresolver.ResolverConfig{
		ResourceManager: resources,
		Logger:          logger.CreateMockLogger(true),
	}).Server()

	type testResource struct {
		name         string
		path         string
		expectStatus int
		expectBody   string
	}

	tests := []testResource{
		{"syncResource", "/api/plugin/sync", 200, "syncResource"},
		{"syncResourceError", "/api/plugin/sync-error", 500, "syncResourceError"},
		{"asyncResource", "/api/plugin/async", 200, "asyncResource"},
		{"asyncResourceError", "/api/plugin/async-error", 500, "asyncResourceError"},
		{"asyncResourceErrorThrow", "/api/plugin/async-error-throw", 500, "asyncResourceErrorThrow"},
	}

	for _, tr := range tests {
		t.Run(tr.name, func(t *testing.T) {
			req := httptest.NewRequest("GET", tr.path, nil)
			resp := utils.Must(server.Test(req))
			defer func() { assert.NoError(t, resp.Body.Close()) }()
			assert.Equal(t, tr.expectStatus, resp.StatusCode)
			assert.Contains(t, utils.Must(utils.ReadCloserToString(resp.Body)), tr.expectBody)
		})
	}

	t.Run("dbquery", func(t *testing.T) {
		req := httptest.NewRequest("GET", "/api/plugin/db", nil)
		resp := utils.Must(server.Test(req))
		defer func() { assert.NoError(t, resp.Body.Close()) }()
		assert.Equal(t, 200, resp.StatusCode)
		assert.Contains(t, utils.Must(utils.ReadCloserToString(resp.Body)), `"name":"testrole2"`)
	})
}
