import io
import sys

from sqlalchemy.testing import mock

from ...migration import MigrationContext
from ...testing import assert_raises
from ...testing import config
from ...testing import eq_
from ...testing import is_
from ...testing import is_false
from ...testing import is_not_
from ...testing import is_true
from ...testing import ne_
from ...testing.fixtures import TestBase


class MigrationTransactionTest(TestBase):
    __backend__ = True

    conn = None

    def _fixture(self, opts):
        self.conn = conn = config.db.connect()

        if opts.get("as_sql", False):
            self.context = MigrationContext.configure(
                dialect=conn.dialect, opts=opts
            )
            self.context.output_buffer = self.context.impl.output_buffer = (
                io.StringIO()
            )
        else:
            self.context = MigrationContext.configure(
                connection=conn, opts=opts
            )
        return self.context

    def teardown_method(self):
        if self.conn:
            self.conn.close()

    def test_proxy_transaction_rollback(self):
        context = self._fixture(
            {"transaction_per_migration": True, "transactional_ddl": True}
        )

        is_false(self.conn.in_transaction())
        proxy = context.begin_transaction(_per_migration=True)
        is_true(self.conn.in_transaction())
        proxy.rollback()
        is_false(self.conn.in_transaction())

    def test_proxy_transaction_commit(self):
        context = self._fixture(
            {"transaction_per_migration": True, "transactional_ddl": True}
        )
        proxy = context.begin_transaction(_per_migration=True)
        is_true(self.conn.in_transaction())
        proxy.commit()
        is_false(self.conn.in_transaction())

    def test_proxy_transaction_contextmanager_commit(self):
        context = self._fixture(
            {"transaction_per_migration": True, "transactional_ddl": True}
        )
        proxy = context.begin_transaction(_per_migration=True)
        is_true(self.conn.in_transaction())
        with proxy:
            pass
        is_false(self.conn.in_transaction())

    def test_proxy_transaction_contextmanager_rollback(self):
        context = self._fixture(
            {"transaction_per_migration": True, "transactional_ddl": True}
        )
        proxy = context.begin_transaction(_per_migration=True)
        is_true(self.conn.in_transaction())

        def go():
            with proxy:
                raise Exception("hi")

        assert_raises(Exception, go)
        is_false(self.conn.in_transaction())

    def test_proxy_transaction_contextmanager_explicit_rollback(self):
        context = self._fixture(
            {"transaction_per_migration": True, "transactional_ddl": True}
        )
        proxy = context.begin_transaction(_per_migration=True)
        is_true(self.conn.in_transaction())

        with proxy:
            is_true(self.conn.in_transaction())
            proxy.rollback()
            is_false(self.conn.in_transaction())

        is_false(self.conn.in_transaction())

    def test_proxy_transaction_contextmanager_explicit_commit(self):
        context = self._fixture(
            {"transaction_per_migration": True, "transactional_ddl": True}
        )
        proxy = context.begin_transaction(_per_migration=True)
        is_true(self.conn.in_transaction())

        with proxy:
            is_true(self.conn.in_transaction())
            proxy.commit()
            is_false(self.conn.in_transaction())

        is_false(self.conn.in_transaction())

    def test_transaction_per_migration_transactional_ddl(self):
        context = self._fixture(
            {"transaction_per_migration": True, "transactional_ddl": True}
        )

        is_false(self.conn.in_transaction())

        with context.begin_transaction():
            is_false(self.conn.in_transaction())
            with context.begin_transaction(_per_migration=True):
                is_true(self.conn.in_transaction())

            is_false(self.conn.in_transaction())
        is_false(self.conn.in_transaction())

    def test_transaction_per_migration_non_transactional_ddl(self):
        context = self._fixture(
            {"transaction_per_migration": True, "transactional_ddl": False}
        )

        is_false(self.conn.in_transaction())

        with context.begin_transaction():
            is_false(self.conn.in_transaction())
            with context.begin_transaction(_per_migration=True):
                is_true(self.conn.in_transaction())

            is_false(self.conn.in_transaction())
        is_false(self.conn.in_transaction())

    def test_transaction_per_all_transactional_ddl(self):
        context = self._fixture({"transactional_ddl": True})

        is_false(self.conn.in_transaction())

        with context.begin_transaction():
            is_true(self.conn.in_transaction())
            with context.begin_transaction(_per_migration=True):
                is_true(self.conn.in_transaction())

            is_true(self.conn.in_transaction())
        is_false(self.conn.in_transaction())

    def test_transaction_per_all_non_transactional_ddl(self):
        context = self._fixture({"transactional_ddl": False})

        is_false(self.conn.in_transaction())

        with context.begin_transaction():
            is_false(self.conn.in_transaction())
            with context.begin_transaction(_per_migration=True):
                is_true(self.conn.in_transaction())

            is_false(self.conn.in_transaction())
        is_false(self.conn.in_transaction())

    def test_transaction_per_all_sqlmode(self):
        context = self._fixture({"as_sql": True})

        context.execute("step 1")
        with context.begin_transaction():
            context.execute("step 2")
            with context.begin_transaction(_per_migration=True):
                context.execute("step 3")

            context.execute("step 4")
        context.execute("step 5")

        if context.impl.transactional_ddl:
            self._assert_impl_steps(
                "step 1",
                "BEGIN",
                "step 2",
                "step 3",
                "step 4",
                "COMMIT",
                "step 5",
            )
        else:
            self._assert_impl_steps(
                "step 1", "step 2", "step 3", "step 4", "step 5"
            )

    def test_transaction_per_migration_sqlmode(self):
        context = self._fixture(
            {"as_sql": True, "transaction_per_migration": True}
        )

        context.execute("step 1")
        with context.begin_transaction():
            context.execute("step 2")
            with context.begin_transaction(_per_migration=True):
                context.execute("step 3")

            context.execute("step 4")
        context.execute("step 5")

        if context.impl.transactional_ddl:
            self._assert_impl_steps(
                "step 1",
                "step 2",
                "BEGIN",
                "step 3",
                "COMMIT",
                "step 4",
                "step 5",
            )
        else:
            self._assert_impl_steps(
                "step 1", "step 2", "step 3", "step 4", "step 5"
            )

    @config.requirements.autocommit_isolation
    def test_autocommit_block(self):
        context = self._fixture({"transaction_per_migration": True})

        is_false(self.conn.in_transaction())

        with context.begin_transaction():
            is_false(self.conn.in_transaction())
            with context.begin_transaction(_per_migration=True):
                is_true(self.conn.in_transaction())

                with context.autocommit_block():
                    # in 1.x, self.conn is separate due to the
                    # execution_options call.  however for future they are the
                    # same connection and there is a "transaction" block
                    # despite autocommit
                    if self.is_sqlalchemy_future:
                        is_(context.connection, self.conn)
                    else:
                        is_not_(context.connection, self.conn)
                        is_false(self.conn.in_transaction())

                    eq_(
                        context.connection._execution_options[
                            "isolation_level"
                        ],
                        "AUTOCOMMIT",
                    )

                ne_(
                    context.connection._execution_options.get(
                        "isolation_level", None
                    ),
                    "AUTOCOMMIT",
                )
                is_true(self.conn.in_transaction())

            is_false(self.conn.in_transaction())
        is_false(self.conn.in_transaction())

    @config.requirements.autocommit_isolation
    def test_autocommit_block_no_transaction(self):
        context = self._fixture({"transaction_per_migration": True})

        is_false(self.conn.in_transaction())

        with context.autocommit_block():
            is_true(context.connection.in_transaction())

            # in 1.x, self.conn is separate due to the execution_options
            # call.  however for future they are the same connection and there
            # is a "transaction" block despite autocommit
            if self.is_sqlalchemy_future:
                is_(context.connection, self.conn)
            else:
                is_not_(context.connection, self.conn)
                is_false(self.conn.in_transaction())

            eq_(
                context.connection._execution_options["isolation_level"],
                "AUTOCOMMIT",
            )

        ne_(
            context.connection._execution_options.get("isolation_level", None),
            "AUTOCOMMIT",
        )

        is_false(self.conn.in_transaction())

    def test_autocommit_block_transactional_ddl_sqlmode(self):
        context = self._fixture(
            {
                "transaction_per_migration": True,
                "transactional_ddl": True,
                "as_sql": True,
            }
        )

        with context.begin_transaction():
            context.execute("step 1")
            with context.begin_transaction(_per_migration=True):
                context.execute("step 2")

                with context.autocommit_block():
                    context.execute("step 3")

                context.execute("step 4")

            context.execute("step 5")

        self._assert_impl_steps(
            "step 1",
            "BEGIN",
            "step 2",
            "COMMIT",
            "step 3",
            "BEGIN",
            "step 4",
            "COMMIT",
            "step 5",
        )

    def test_autocommit_block_nontransactional_ddl_sqlmode(self):
        context = self._fixture(
            {
                "transaction_per_migration": True,
                "transactional_ddl": False,
                "as_sql": True,
            }
        )

        with context.begin_transaction():
            context.execute("step 1")
            with context.begin_transaction(_per_migration=True):
                context.execute("step 2")

                with context.autocommit_block():
                    context.execute("step 3")

                context.execute("step 4")

            context.execute("step 5")

        self._assert_impl_steps(
            "step 1", "step 2", "step 3", "step 4", "step 5"
        )

    def _assert_impl_steps(self, *steps):
        to_check = self.context.output_buffer.getvalue()

        self.context.impl.output_buffer = buf = io.StringIO()
        for step in steps:
            if step == "BEGIN":
                self.context.impl.emit_begin()
            elif step == "COMMIT":
                self.context.impl.emit_commit()
            else:
                self.context.impl._exec(step)

        eq_(to_check, buf.getvalue())


class AutocommitBlockMockTest(TestBase):
    """Unit tests for :meth:`.MigrationContext.autocommit_block` that
    exercise the transaction / isolation-level state machine using mock
    connections.  These cover exception paths and externally-managed
    transactions that are difficult to reproduce against a live database.
    """

    def _make_context(
        self,
        in_external_transaction=False,
        transactional_ddl=True,
    ):
        """Build a :class:`.MigrationContext` backed by mock objects.

        Returns ``(context, mock_conn, fake_trans)`` so tests can assert
        against the mock state after each operation.
        """
        # Track fake transaction state so in_transaction() /
        # get_transaction() reflect commits and rollbacks.
        tx_active = [in_external_transaction]
        committed = [False]
        rolled_back = [False]

        fake_trans = mock.MagicMock(name="fake_trans")

        def _mark_committed():
            committed[0] = True
            tx_active[0] = False

        def _mark_rolled_back():
            rolled_back[0] = True
            tx_active[0] = False

        fake_trans.commit.side_effect = _mark_committed
        fake_trans.rollback.side_effect = _mark_rolled_back

        mock_conn = mock.MagicMock(name="connection")
        mock_conn.in_transaction.side_effect = lambda: tx_active[0]
        mock_conn.get_isolation_level.return_value = "READ COMMITTED"
        mock_conn.execution_options.return_value = mock_conn
        mock_conn.begin.return_value = fake_trans
        mock_conn.get_transaction.side_effect = (
            lambda: fake_trans if tx_active[0] else None
        )

        dialect = mock.MagicMock()
        dialect.name = "postgresql"

        context = MigrationContext(
            dialect,
            mock_conn,
            {
                "transaction_per_migration": True,
                "transactional_ddl": transactional_ddl,
            },
        )
        # Force transactional_ddl on the impl — the mock dialect does
        # not resolve to PostgresqlImpl automatically.
        context.impl.transactional_ddl = transactional_ddl

        if in_external_transaction:
            is_true(context._in_external_transaction)

        return context, mock_conn, fake_trans

    # ---- Exception-path tests ----------------------------------------

    def test_autocommit_block_exception_not_masked(self):
        """An exception raised inside the autocommit block must propagate
        unchanged; fake_trans rollback failures must not mask it."""

        context, mock_conn, fake_trans = self._make_context()

        def raise_in_block():
            with context.autocommit_block():
                raise ValueError("original migration error")

        assert_raises(ValueError, raise_in_block)

        # The original exception was preserved; fake_trans was rolled
        # back (not committed) to avoid masking.
        is_true(fake_trans.rollback.called)
        is_false(fake_trans.commit.called)

    def test_autocommit_block_exception_restores_connection(self):
        """The connection and impl.connection references must always
        point back to the original (base) connection after exit, even
        when an exception propagates through the yield."""

        context, mock_conn, fake_trans = self._make_context()

        def raise_in_block():
            with context.autocommit_block():
                # Inside the block, connection may differ (1.x compat).
                raise ValueError("boom")

        assert_raises(ValueError, raise_in_block)

        is_(context.connection, mock_conn)
        is_(context.impl.connection, mock_conn)

    def test_autocommit_block_exception_no_rebegin(self):
        """When an exception propagates out of the block, no new
        transaction should be started — the error state must not be
        hidden behind a fresh transaction."""

        context, mock_conn, fake_trans = self._make_context(
            in_external_transaction=True,
        )

        # Snapshot how many times begin() was called before the block.
        begin_count_before = mock_conn.begin.call_count

        def raise_in_block():
            with context.autocommit_block():
                raise ValueError("boom")

        assert_raises(ValueError, raise_in_block)

        # Only the one begin() call from inside autocommit_block
        # (the fake_trans begin).  No re-begin on the exception path.
        eq_(mock_conn.begin.call_count, begin_count_before + 1)
        is_(context._transaction, None)

    # ---- Normal-path connection restoration --------------------------

    def test_autocommit_block_normal_restores_connection(self):
        """On the happy path the original connection is restored."""

        context, mock_conn, fake_trans = self._make_context()

        with context.autocommit_block():
            pass

        is_(context.connection, mock_conn)
        is_(context.impl.connection, mock_conn)

    def test_autocommit_block_normal_isolation_restored(self):
        """The original isolation level must be re-applied on exit."""

        context, mock_conn, fake_trans = self._make_context()

        with context.autocommit_block():
            pass

        # execution_options is called twice: once to set AUTOCOMMIT,
        # once to restore the original level.
        calls = mock_conn.execution_options.call_args_list
        eq_(len(calls), 2)
        eq_(calls[0], mock.call(isolation_level="AUTOCOMMIT"))
        eq_(calls[1], mock.call(isolation_level="READ COMMITTED"))

    # ---- External-transaction state bookkeeping ----------------------

    def test_autocommit_block_updates_external_transaction_flag(self):
        """After autocommit_block commits the caller's external
        transaction and re-begins a new one, _in_external_transaction
        must be set to False so subsequent begin_transaction() calls
        manage the new transaction rather than returning nullcontext."""

        context, mock_conn, fake_trans = self._make_context(
            in_external_transaction=True,
        )

        with context.autocommit_block():
            pass

        # The flag has been cleared.
        is_false(context._in_external_transaction)

        # A new internal transaction is active.
        is_not_(context._transaction, None)

        # begin_transaction() now returns a real _ProxyTransaction
        # instead of nullcontext, so it can properly manage (commit)
        # the new transaction.
        proxy = context.begin_transaction(_per_migration=True)
        from ...migration import _ProxyTransaction

        is_true(isinstance(proxy, _ProxyTransaction))

        # Cleaning up: exit the proxy → commits the transaction.
        with proxy:
            pass

    def test_autocommit_block_external_tx_rebegin_allows_subsequent(
        self,
    ):
        """Full scenario: external connection → autocommit_block →
        a subsequent begin_transaction(_per_migration=True) must start
        a real transaction that gets committed on proxy exit."""

        context, mock_conn, fake_trans = self._make_context(
            in_external_transaction=True,
        )

        # Simulate the outer begin_transaction() that env.py calls.
        # With an external transaction this returns nullcontext().
        outer = context.begin_transaction()
        from contextlib import _GeneratorContextManager  # noqa: F401

        with outer:
            with context.autocommit_block():
                pass

            # After the autocommit block the external transaction flag
            # is cleared, so begin_transaction(_per_migration=True)
            # returns a _ProxyTransaction that commits the new tx.
            inner = context.begin_transaction(_per_migration=True)
            from ...migration import _ProxyTransaction

            is_true(isinstance(inner, _ProxyTransaction))

            with inner:
                pass

        # After the inner proxy exits, the transaction is committed.
        is_(context._transaction, None)

    def test_autocommit_block_exception_external_tx_flag_unchanged(
        self,
    ):
        """When an exception propagates through the block, the
        re-begin is skipped, so _in_external_transaction should
        remain as-is (no new internal transaction was started)."""

        context, mock_conn, fake_trans = self._make_context(
            in_external_transaction=True,
        )

        def raise_in_block():
            with context.autocommit_block():
                raise ValueError("boom")

        assert_raises(ValueError, raise_in_block)

        # On the exception path, _in_external_transaction is NOT
        # changed because no re-begin happened.
        is_true(context._in_external_transaction)
        is_(context._transaction, None)

    def test_autocommit_block_rollback_swallows_secondary_error(self):
        """If fake_trans.rollback() itself raises while an exception
        is already propagating, the secondary error must be swallowed
        so the original exception is preserved."""

        context, mock_conn, fake_trans = self._make_context()
        fake_trans.rollback.side_effect = RuntimeError(
            "secondary rollback failure"
        )

        def raise_in_block():
            with context.autocommit_block():
                raise ValueError("original error")

        # Must raise ValueError, NOT RuntimeError.
        assert_raises(ValueError, raise_in_block)

        # Connection still restored despite the rollback failure.
        is_(context.connection, mock_conn)
        is_(context.impl.connection, mock_conn)
