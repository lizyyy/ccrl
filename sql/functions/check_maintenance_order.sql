CREATE FUNCTION @extschema@.check_maintenance_order()
    RETURNS TABLE (
        execution_order int
        , parent_table text
        , maintenance_order int
        , automatic_maintenance text
        , duplicate_order boolean
        , warnings text[]
    )
    LANGUAGE sql STABLE
    SET search_path = @extschema@, pg_catalog, pg_temp
AS $$
/*
 * Read-only inspection function that shows the order in which run_maintenance()
 * and run_maintenance_proc() will process partition sets.
 *
 * Uses the same ordering logic as run_maintenance:
 *   ORDER BY maintenance_order ASC NULLS LAST, parent_table ASC NULLS LAST
 *
 * Flags duplicate maintenance_order values and provides per-row warnings to
 * help DBAs understand and troubleshoot their maintenance configuration.
 *
 * This function does NOT change any data, enforce uniqueness, or alter the
 * existing maintenance semantics. It is purely diagnostic.
 *
 * Warnings produced:
 *   - "duplicate maintenance_order value: <N>"  – another partition set shares
 *     the same non-NULL maintenance_order; relative order among ties falls back
 *     to parent_table name.
 *   - "maintenance_order is NULL; will run after all explicitly ordered sets"
 *   - "automatic_maintenance is off; skipped by run_maintenance() when called
 *     without a specific parent_table"
 *   - "undo_in_progress is true; maintenance is currently skipped for this
 *     partition set"
 */

    WITH ordered AS (
        SELECT
            row_number() OVER (
                ORDER BY c.maintenance_order ASC NULLS LAST
                       , c.parent_table ASC NULLS LAST
            )::int AS execution_order
            , c.parent_table
            , c.maintenance_order
            , c.automatic_maintenance
            , c.undo_in_progress
            , count(*) OVER (PARTITION BY c.maintenance_order) AS dup_count
        FROM @extschema@.part_config c
    )
    SELECT
        o.execution_order
        , o.parent_table
        , o.maintenance_order
        , o.automatic_maintenance
        , CASE
            WHEN o.maintenance_order IS NOT NULL AND o.dup_count > 1 THEN true
            ELSE false
          END AS duplicate_order
        , array_remove(ARRAY[
            CASE
                WHEN o.maintenance_order IS NOT NULL AND o.dup_count > 1
                THEN format('duplicate maintenance_order value: %s', o.maintenance_order)
            END
            , CASE
                WHEN o.maintenance_order IS NULL
                THEN 'maintenance_order is NULL; will run after all explicitly ordered sets'
              END
            , CASE
                WHEN o.automatic_maintenance = 'off'
                THEN 'automatic_maintenance is off; skipped by run_maintenance() when called without a specific parent_table'
              END
            , CASE
                WHEN o.undo_in_progress
                THEN 'undo_in_progress is true; maintenance is currently skipped for this partition set'
              END
          ], NULL) AS warnings
    FROM ordered o
    ORDER BY o.execution_order;
$$;
