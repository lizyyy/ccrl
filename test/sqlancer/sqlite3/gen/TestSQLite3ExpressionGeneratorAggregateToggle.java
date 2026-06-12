package sqlancer.sqlite3.gen;

import static org.junit.jupiter.api.Assertions.assertDoesNotThrow;
import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertFalse;
import static org.junit.jupiter.api.Assertions.assertTrue;

import java.lang.reflect.Field;
import java.util.ArrayList;
import java.util.List;

import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.Test;

import sqlancer.MainOptions;
import sqlancer.Randomly;
import sqlancer.sqlite3.SQLite3GlobalState;
import sqlancer.sqlite3.SQLite3Options;
import sqlancer.sqlite3.ast.SQLite3Aggregate;
import sqlancer.sqlite3.ast.SQLite3Expression;

/**
 * Regression test for the aggregate function toggle state inconsistency in
 * {@link SQLite3ExpressionGenerator}.
 *
 * <p>
 * Previously the generator had two separate boolean fields — {@code allowAggregateFunctions} and
 * {@code allowAggreates} (typo) — that controlled aggregate generation through different code paths.
 * {@code allowAggregateFunctions()} only set one of them, so calling it did not reliably enable
 * aggregate generation. {@code getHavingClause()} set the other one and mutated {@code this},
 * leaking state to subsequent calls.
 * </p>
 *
 * <p>
 * The fix unifies both into a single {@code allowAggregateFunctions} field and ensures both code
 * paths are gated by it.
 * </p>
 */
class TestSQLite3ExpressionGeneratorAggregateToggle {

    private SQLite3GlobalState state;

    @BeforeEach
    void setUp() {
        Randomly.initialize(MainOptions.DEFAULT_OPTIONS);
        state = new SQLite3GlobalState();
        state.setRandomly(new Randomly(42L));
        state.setMainOptions(MainOptions.DEFAULT_OPTIONS);
        state.setDbmsSpecificOptions(new SQLite3Options());
        state.setDatabaseName("test");
    }

    /**
     * The old typo field {@code allowAggreates} must not exist. This prevents regression of the
     * dual-field bug.
     */
    @Test
    void testAllowAggreatesTypoFieldRemoved() {
        assertDoesNotThrow(() -> {
            Field field = SQLite3ExpressionGenerator.class.getDeclaredField("allowAggregateFunctions");
            field.setAccessible(true);
            // The unified field must exist and be of type boolean
            assertEquals(boolean.class, field.getType());
        }, "The unified 'allowAggregateFunctions' field must exist");

        // The old typo field must NOT exist
        boolean typoFieldExists = true;
        try {
            SQLite3ExpressionGenerator.class.getDeclaredField("allowAggreates");
        } catch (NoSuchFieldException e) {
            typoFieldExists = false;
        }
        assertFalse(typoFieldExists,
                "The typo field 'allowAggreates' must be removed to prevent state inconsistency");
    }

    /**
     * {@code allowAggregateFunctions()} must enable aggregate generation through the unified flag.
     */
    @Test
    void testAllowAggregateFunctionsBuilderEnablesFlag() throws Exception {
        SQLite3ExpressionGenerator gen = new SQLite3ExpressionGenerator(state);
        SQLite3ExpressionGenerator aggGen = gen.allowAggregateFunctions();

        Field field = SQLite3ExpressionGenerator.class.getDeclaredField("allowAggregateFunctions");
        field.setAccessible(true);

        assertTrue((boolean) field.get(aggGen),
                "allowAggregateFunctions() must set the unified flag to true on the returned copy");
        assertFalse((boolean) field.get(gen),
                "allowAggregateFunctions() must not mutate the original generator");
    }

    /**
     * {@code getHavingClause()} must enable the unified flag so that subsequent expression
     * generation on the same instance can produce aggregates through both code paths.
     */
    @Test
    void testGetHavingClauseEnablesUnifiedFlag() throws Exception {
        SQLite3ExpressionGenerator gen = new SQLite3ExpressionGenerator(state);

        Field field = SQLite3ExpressionGenerator.class.getDeclaredField("allowAggregateFunctions");
        field.setAccessible(true);

        assertFalse((boolean) field.get(gen),
                "The unified flag must be false by default");

        gen.getHavingClause();

        assertTrue((boolean) field.get(gen),
                "getHavingClause() must set the unified 'allowAggregateFunctions' flag to true");
    }

    /**
     * Builder methods must not leak state to the original generator. This tests all builder
     * methods that use the copy constructor.
     */
    @Test
    void testBuilderMethodsDoNotLeakState() throws Exception {
        SQLite3ExpressionGenerator gen = new SQLite3ExpressionGenerator(state);

        Field aggField = SQLite3ExpressionGenerator.class.getDeclaredField("allowAggregateFunctions");
        aggField.setAccessible(true);

        // Call various builder methods — none should mutate the original
        gen.allowAggregateFunctions();
        gen.allowMatchClause();
        gen.allowSubqueries();
        gen.deterministicOnly();
        gen.tryToGenerateKnownResult();

        assertFalse((boolean) aggField.get(gen),
                "Builder methods must not mutate the original generator's allowAggregateFunctions flag");
    }

    /**
     * Behavioral test: with {@code allowAggregateFunctions()} enabled, the generator should produce
     * {@link SQLite3Aggregate} nodes. Without it, no aggregates should appear at the top level.
     */
    @Test
    void testAllowAggregateFunctionsProducesAggregates() {
        // With aggregates disabled, no top-level expression should be an aggregate
        SQLite3ExpressionGenerator noAggGen = new SQLite3ExpressionGenerator(state);
        int aggregateCountWithout = 0;
        for (int i = 0; i < 200; i++) {
            SQLite3Expression expr = noAggGen.generateExpression();
            if (expr instanceof SQLite3Aggregate) {
                aggregateCountWithout++;
            }
        }
        assertEquals(0, aggregateCountWithout,
                "Without allowAggregateFunctions(), no top-level expression should be an aggregate");

        // Reset random for deterministic comparison
        state.setRandomly(new Randomly(42L));

        // With aggregates enabled, many top-level expressions should be aggregates
        SQLite3ExpressionGenerator aggGen = new SQLite3ExpressionGenerator(state).allowAggregateFunctions();
        List<SQLite3Expression> aggregates = new ArrayList<>();
        for (int i = 0; i < 200; i++) {
            SQLite3Expression expr = aggGen.generateExpression();
            if (expr instanceof SQLite3Aggregate) {
                aggregates.add(expr);
            }
        }
        assertTrue(aggregates.size() > 20,
                "With allowAggregateFunctions(), a significant number of expressions should be aggregates, "
                        + "but only got " + aggregates.size() + "/200");
    }

    /**
     * Behavioral test: after {@code getHavingClause()}, subsequent {@code generateExpression()}
     * calls should also be able to produce aggregates (the flag persists on the same instance).
     */
    @Test
    void testGetHavingClauseEnablesAggregatesForSubsequentCalls() {
        SQLite3ExpressionGenerator gen = new SQLite3ExpressionGenerator(state);

        // Call getHavingClause() — this should enable the unified flag
        gen.getHavingClause();

        // Reset random for deterministic results
        state.setRandomly(new Randomly(99L));

        // Subsequent expression generation should be able to produce aggregates
        List<SQLite3Expression> aggregates = new ArrayList<>();
        for (int i = 0; i < 200; i++) {
            SQLite3Expression expr = gen.generateExpression();
            if (expr instanceof SQLite3Aggregate) {
                aggregates.add(expr);
            }
        }
        assertTrue(aggregates.size() > 20,
                "After getHavingClause(), subsequent generateExpression() should produce aggregates, "
                        + "but only got " + aggregates.size() + "/200");
    }
}
