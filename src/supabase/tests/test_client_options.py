from supabase_auth import AsyncMemoryStorage, SyncMemoryStorage

from supabase import AClientOptions, ClientOptions


class TestClientOptions:
    async def test_replace_returns_updated_aclient_options(self) -> None:
        storage = AsyncMemoryStorage()
        await storage.set_item("key", "value")
        options = AClientOptions(
            schema="schema",
            headers={"key": "value"},
            auto_refresh_token=False,
            persist_session=False,
            storage=storage,
        )

        actual = options.replace(schema="new schema")
        expected = AClientOptions(
            schema="new schema",
            headers={"key": "value"},
            auto_refresh_token=False,
            persist_session=False,
            storage=storage,
        )

        assert actual == expected

    def test_replace_returns_updated_options(self) -> None:
        storage = SyncMemoryStorage()
        storage.set_item("key", "value")
        options = ClientOptions(
            schema="schema",
            headers={"key": "value"},
            auto_refresh_token=False,
            persist_session=False,
            storage=storage,
        )

        actual = options.replace(schema="new schema")
        assert actual
        expected = ClientOptions(
            schema="new schema",
            headers={"key": "value"},
            auto_refresh_token=False,
            persist_session=False,
            storage=storage,
        )

        assert actual == expected

    def test_replace_updates_only_new_options(self) -> None:
        # Arrange
        storage = SyncMemoryStorage()
        storage.set_item("key", "value")
        options = ClientOptions(storage=storage)
        new_options = options.replace()

        # Act
        new_options.storage.set_item("key", "new_value")

        # Assert
        assert options.storage.get_item("key") == "new_value"
        assert new_options.storage.get_item("key") == "new_value"

    # ── falsy-value preservation ──────────────────────────────────────────

    def test_sync_replace_preserves_false_auto_refresh_token(self) -> None:
        options = ClientOptions(auto_refresh_token=True)
        new_options = options.replace(auto_refresh_token=False)
        assert new_options.auto_refresh_token is False

    def test_sync_replace_preserves_false_persist_session(self) -> None:
        options = ClientOptions(persist_session=True)
        new_options = options.replace(persist_session=False)
        assert new_options.persist_session is False

    def test_sync_replace_preserves_zero_timeout(self) -> None:
        options = ClientOptions(
            postgrest_client_timeout=30,
            storage_client_timeout=30,
            function_client_timeout=30,
        )
        new_options = options.replace(
            postgrest_client_timeout=0,
            storage_client_timeout=0,
            function_client_timeout=0,
        )
        assert new_options.postgrest_client_timeout == 0
        assert new_options.storage_client_timeout == 0
        assert new_options.function_client_timeout == 0

    def test_sync_replace_keeps_original_when_not_passed(self) -> None:
        storage = SyncMemoryStorage()
        options = ClientOptions(
            schema="custom",
            headers={"X-Key": "val"},
            auto_refresh_token=False,
            persist_session=False,
            postgrest_client_timeout=42,
            storage_client_timeout=99,
            function_client_timeout=77,
            flow_type="implicit",
            storage=storage,
        )
        new_options = options.replace()
        assert new_options.schema == "custom"
        assert new_options.headers == {"X-Key": "val"}
        assert new_options.auto_refresh_token is False
        assert new_options.persist_session is False
        assert new_options.postgrest_client_timeout == 42
        assert new_options.storage_client_timeout == 99
        assert new_options.function_client_timeout == 77
        assert new_options.flow_type == "implicit"
        assert new_options.storage is storage

    def test_sync_replace_mixes_falsy_and_inherited(self) -> None:
        options = ClientOptions(
            auto_refresh_token=True,
            persist_session=True,
            postgrest_client_timeout=30,
            schema="old",
        )
        new_options = options.replace(
            auto_refresh_token=False,
            postgrest_client_timeout=0,
        )
        # Explicitly overridden to falsy
        assert new_options.auto_refresh_token is False
        assert new_options.postgrest_client_timeout == 0
        # Inherited from original
        assert new_options.persist_session is True
        assert new_options.schema == "old"

    async def test_async_replace_preserves_false_auto_refresh_token(self) -> None:
        options = AClientOptions(auto_refresh_token=True)
        new_options = options.replace(auto_refresh_token=False)
        assert new_options.auto_refresh_token is False

    async def test_async_replace_preserves_false_persist_session(self) -> None:
        options = AClientOptions(persist_session=True)
        new_options = options.replace(persist_session=False)
        assert new_options.persist_session is False

    async def test_async_replace_preserves_zero_timeout(self) -> None:
        options = AClientOptions(
            postgrest_client_timeout=30,
            storage_client_timeout=30,
            function_client_timeout=30,
        )
        new_options = options.replace(
            postgrest_client_timeout=0,
            storage_client_timeout=0,
            function_client_timeout=0,
        )
        assert new_options.postgrest_client_timeout == 0
        assert new_options.storage_client_timeout == 0
        assert new_options.function_client_timeout == 0

    async def test_async_replace_keeps_original_when_not_passed(self) -> None:
        storage = AsyncMemoryStorage()
        options = AClientOptions(
            schema="custom",
            headers={"X-Key": "val"},
            auto_refresh_token=False,
            persist_session=False,
            postgrest_client_timeout=42,
            storage_client_timeout=99,
            function_client_timeout=77,
            flow_type="implicit",
            storage=storage,
        )
        new_options = options.replace()
        assert new_options.schema == "custom"
        assert new_options.headers == {"X-Key": "val"}
        assert new_options.auto_refresh_token is False
        assert new_options.persist_session is False
        assert new_options.postgrest_client_timeout == 42
        assert new_options.storage_client_timeout == 99
        assert new_options.function_client_timeout == 77
        assert new_options.flow_type == "implicit"
        assert new_options.storage is storage

    async def test_async_replace_mixes_falsy_and_inherited(self) -> None:
        options = AClientOptions(
            auto_refresh_token=True,
            persist_session=True,
            postgrest_client_timeout=30,
            schema="old",
        )
        new_options = options.replace(
            auto_refresh_token=False,
            postgrest_client_timeout=0,
        )
        assert new_options.auto_refresh_token is False
        assert new_options.postgrest_client_timeout == 0
        assert new_options.persist_session is True
        assert new_options.schema == "old"
