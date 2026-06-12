package sqlancer.sqlite3.gen;

import static org.junit.jupiter.api.Assertions.assertFalse;
import static org.junit.jupiter.api.Assertions.assertTrue;

import java.lang.reflect.Field;

import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.Test;

import sqlancer.MainOptions;
import sqlancer.Randomly;
import sqlancer.sqlite3.SQLite3GlobalState;
import sqlancer.sqlite3.SQLite3Options;

public class SQLite3ExpressionGeneratorTest {

    private SQLite3GlobalState globalState;

    @BeforeEach
    public void setUp() {
        globalState = new SQLite3GlobalState();
        globalState.setRandomly(new Randomly());
        globalState.setMainOptions(new MainOptions());
        globalState.setDbmsSpecificOptions(new SQLite3Options());
    }

    private static boolean getAllowAggregateFunctions(SQLite3ExpressionGenerator gen) throws Exception {
        Field field = SQLite3ExpressionGenerator.class.getDeclaredField("allowAggregateFunctions");
        field.setAccessible(true);
        return field.getBoolean(gen);
    }

    @Test
    public void testAggregateFunctionsDisabledByDefault() throws Exception {
        SQLite3ExpressionGenerator gen = new SQLite3ExpressionGenerator(globalState);
        assertFalse(getAllowAggregateFunctions(gen));
    }

    @Test
    public void testAllowAggregateFunctionsReturnsEnabledCopy() throws Exception {
        SQLite3ExpressionGenerator gen = new SQLite3ExpressionGenerator(globalState);
        SQLite3ExpressionGenerator withAgg = gen.allowAggregateFunctions();
        assertTrue(getAllowAggregateFunctions(withAgg));
    }

    @Test
    public void testAllowAggregateFunctionsDoesNotMutateOriginal() throws Exception {
        SQLite3ExpressionGenerator gen = new SQLite3ExpressionGenerator(globalState);
        gen.allowAggregateFunctions();
        assertFalse(getAllowAggregateFunctions(gen));
    }

    @Test
    public void testCopyConstructorPreservesAggregateFlag() throws Exception {
        SQLite3ExpressionGenerator gen = new SQLite3ExpressionGenerator(globalState).allowAggregateFunctions();
        SQLite3ExpressionGenerator copy = new SQLite3ExpressionGenerator(gen);
        assertTrue(getAllowAggregateFunctions(copy));
    }

    @Test
    public void testGetHavingClauseResetsAggregateFlag() throws Exception {
        SQLite3ExpressionGenerator gen = new SQLite3ExpressionGenerator(globalState);
        assertFalse(getAllowAggregateFunctions(gen));
        gen.getHavingClause();
        assertFalse(getAllowAggregateFunctions(gen), "getHavingClause must reset allowAggregateFunctions to false");
    }

    @Test
    public void testGetHavingClauseDoesNotAffectCopiedGenerator() throws Exception {
        SQLite3ExpressionGenerator original = new SQLite3ExpressionGenerator(globalState);
        SQLite3ExpressionGenerator copy = new SQLite3ExpressionGenerator(original);
        copy.getHavingClause();
        assertFalse(getAllowAggregateFunctions(original));
        assertFalse(getAllowAggregateFunctions(copy));
    }
}
