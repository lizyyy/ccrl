from supabase_auth import AsyncMemoryStorage, SyncMemoryStorage

from supabase import AClientOptions, ClientOptions


class TestClientOptions:
    def test_replace_preserves_falsy_booleans_sync(self) -> None:
        options = ClientOptions()
        assert options.auto_refresh_token is True
        assert options.persist_session is True

        replaced = options.replace(auto_refresh_token=False, persist_session=False)

        assert replaced.auto_refresh_token is False
        assert replaced.persist_session is False

    async def test_replace_preserves_falsy_booleans_async(self) -> None:
        options = AClientOptions()
        assert options.auto_refresh_token is True
        assert options.persist_session is True

        replaced = options.replace(auto_refresh_token=False, persist_session=False)

        assert replaced.auto_refresh_token is False
        assert replaced.persist_session is False

    def test_replace_preserves_zero_timeout_sync(self) -> None:
        options = ClientOptions(postgrest_client_timeout=30, storage_client_timeout=30)

        replaced = options.replace(
            postgrest_client_timeout=0, storage_client_timeout=0
        )

        assert replaced.postgrest_client_timeout == 0
        assert replaced.storage_client_timeout == 0

    async def test_replace_preserves_zero_timeout_async(self) -> None:
        options = AClientOptions(
            postgrest_client_timeout=30, storage_client_timeout=30
        )

        replaced = options.replace(
            postgrest_client_timeout=0, storage_client_timeout=0
        )

        assert replaced.postgrest_client_timeout == 0
        assert replaced.storage_client_timeout == 0

    def test_replace_keeps_defaults_when_not_passed_sync(self) -> None:
        options = ClientOptions(
            schema="custom",
            auto_refresh_token=False,
            persist_session=False,
            postgrest_client_timeout=99,
        )

        replaced = options.replace(schema="new_schema")

        assert replaced.schema == "new_schema"
        assert replaced.auto_refresh_token is False
        assert replaced.persist_session is False
        assert replaced.postgrest_client_timeout == 99

    async def test_replace_keeps_defaults_when_not_passed_async(self) -> None:
        options = AClientOptions(
            schema="custom",
            auto_refresh_token=False,
            persist_session=False,
            postgrest_client_timeout=99,
        )

        replaced = options.replace(schema="new_schema")

        assert replaced.schema == "new_schema"
        assert replaced.auto_refresh_token is False
        assert replaced.persist_session is False
        assert replaced.postgrest_client_timeout == 99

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
