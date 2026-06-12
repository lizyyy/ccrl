"""
Standalone test to reproduce the FK filter bug.

This test demonstrates that when a table is excluded via include_name,
autogenerate still generates FK diffs pointing to that excluded table.
"""
from sqlalchemy import MetaData, Table, Column, Integer, String, ForeignKeyConstraint
from alembic.autogenerate import compare_metadata
from alembic.migration import MigrationContext
from alembic.operations import ops


def test_add_fk_to_filtered_table():
    """
    Scenario: Metadata has FK to a table that is excluded by include_name.
    DB does not have this FK.

    Bug: autogenerate generates an 'add_fk' op that references the excluded table.
    Expected: No FK diff should be generated for excluded referred tables.
    """
    # DB schema: child table WITHOUT FK, parent table exists
    db_metadata = MetaData()
    Table("parent", db_metadata, Column("id", Integer, primary_key=True))
    Table(
        "child",
        db_metadata,
        Column("id", Integer, primary_key=True),
        Column("parent_id", Integer),
        # NO FK to parent in DB
    )

    # Model schema: child table WITH FK to parent
    model_metadata = MetaData()
    # parent IS in model metadata (needed for FK resolution) but excluded by filter
    Table("parent", model_metadata, Column("id", Integer, primary_key=True))
    Table(
        "child",
        model_metadata,
        Column("id", Integer, primary_key=True),
        Column("parent_id", Integer),
        ForeignKeyConstraint(["parent_id"], ["parent.id"]),
    )

    # Create an in-memory SQLite DB with the DB schema
    from sqlalchemy import create_engine
    engine = create_engine("sqlite:///:memory:")
    db_metadata.create_all(engine)

    # Filter: exclude 'parent' table
    def include_name(name, type_, parent_names):
        if type_ == "table" and name == "parent":
            return False
        return True

    # Run autogenerate comparison
    with engine.connect() as conn:
        mc = MigrationContext.configure(
            connection=conn,
            opts={
                "include_name": include_name,
                "target_metadata": model_metadata,
            },
        )
        diffs = compare_metadata(mc, model_metadata)

    print("Diffs found:")
    for diff in diffs:
        print(f"  {diff}")

    # Check if any diff references the excluded 'parent' table
    # Diffs are tuples like ('add_fk', ForeignKeyConstraint(...)) or ('remove_fk', ...)
    fk_diffs = [d for d in diffs if d[0] in ('add_fk', 'remove_fk')]

    if fk_diffs:
        print("\n❌ BUG REPRODUCED: FK diff generated for excluded referred table!")
        for diff in fk_diffs:
            print(f"  {diff[0]}: {diff[1]}")
        return False
    else:
        print("\n✓ No FK diffs for excluded referred table")
        return True


def test_remove_fk_to_filtered_table():
    """
    Scenario: DB has FK to a table that is excluded by include_name.
    Metadata does not have this FK.

    Bug: autogenerate generates a 'remove_fk' op for an FK pointing to an excluded table.
    Expected: No FK diff should be generated for excluded referred tables.
    """
    # DB schema: child table WITH FK to parent
    db_metadata = MetaData()
    Table("parent", db_metadata, Column("id", Integer, primary_key=True))
    Table(
        "child",
        db_metadata,
        Column("id", Integer, primary_key=True),
        Column("parent_id", Integer),
        ForeignKeyConstraint(["parent_id"], ["parent.id"]),
    )

    # Model schema: child table WITHOUT FK
    model_metadata = MetaData()
    Table(
        "child",
        model_metadata,
        Column("id", Integer, primary_key=True),
        Column("parent_id", Integer),
        # NO FK to parent
    )

    # Create an in-memory SQLite DB with the DB schema
    from sqlalchemy import create_engine
    engine = create_engine("sqlite:///:memory:")
    db_metadata.create_all(engine)

    # Filter: exclude 'parent' table
    def include_name(name, type_, parent_names):
        if type_ == "table" and name == "parent":
            return False
        return True

    # Run autogenerate comparison
    with engine.connect() as conn:
        mc = MigrationContext.configure(
            connection=conn,
            opts={
                "include_name": include_name,
                "target_metadata": model_metadata,
            },
        )
        diffs = compare_metadata(mc, model_metadata)

    print("Diffs found:")
    for diff in diffs:
        print(f"  {diff}")

    # Check if any diff references the excluded 'parent' table
    # Diffs are tuples like ('add_fk', ForeignKeyConstraint(...)) or ('remove_fk', ...)
    fk_diffs = [d for d in diffs if d[0] in ('add_fk', 'remove_fk')]

    if fk_diffs:
        print("\n❌ BUG REPRODUCED: FK diff generated for excluded referred table!")
        for diff in fk_diffs:
            print(f"  {diff[0]}: {diff[1]}")
        return False
    else:
        print("\n✓ No FK diffs for excluded referred table")
        return True


if __name__ == "__main__":
    print("=" * 70)
    print("Test 1: Add FK to filtered table")
    print("=" * 70)
    result1 = test_add_fk_to_filtered_table()

    print("\n" + "=" * 70)
    print("Test 2: Remove FK to filtered table")
    print("=" * 70)
    result2 = test_remove_fk_to_filtered_table()

    print("\n" + "=" * 70)
    print("Summary")
    print("=" * 70)
    print(f"Test 1 (add FK): {'PASS' if result1 else 'FAIL'}")
    print(f"Test 2 (remove FK): {'PASS' if result2 else 'FAIL'}")
