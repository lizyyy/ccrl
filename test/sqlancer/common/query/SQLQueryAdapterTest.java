package sqlancer.common.query;

import java.sql.SQLException;

import org.junit.jupiter.api.Test;

import static org.junit.jupiter.api.Assertions.assertDoesNotThrow;
import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertThrows;
import static org.junit.jupiter.api.Assertions.assertTrue;

public class SQLQueryAdapterTest {

    /**
     * Regression test: some JDBC drivers return exceptions whose getMessage() is null. Previously this caused
     * checkException() to throw an IllegalArgumentException (from ExpectedErrors.errorIsExpected(null)), masking the
     * real SQL error. Now it should fall through to the AssertionError that carries the original query text.
     */
    @Test
    public void testCheckExceptionWithNullMessageThrowsAssertionError() {
        String sql = "SELECT * FROM t";
        SQLQueryAdapter adapter = new SQLQueryAdapter(sql, new ExpectedErrors());

        // SQLException with no message — getMessage() returns null
        Exception nullMessageException = new SQLException();

        AssertionError error = assertThrows(AssertionError.class, () -> adapter.checkException(nullMessageException));
        // The AssertionError message should contain the original SQL so users can diagnose failures
        assertTrue(error.getMessage().contains(sql),
                "AssertionError should contain the original SQL, but was: " + error.getMessage());
        // The original exception must be preserved as the cause
        assertEquals(nullMessageException, error.getCause());
    }

    @Test
    public void testCheckExceptionWithNullMessageInCauseChain() {
        String sql = "INSERT INTO t VALUES (1)";
        SQLQueryAdapter adapter = new SQLQueryAdapter(sql, new ExpectedErrors());

        // Outer exception has null message; cause also has null message
        Exception cause = new SQLException();
        Exception outer = new RuntimeException((String) null, cause);

        AssertionError error = assertThrows(AssertionError.class, () -> adapter.checkException(outer));
        assertTrue(error.getMessage().contains(sql));
        assertEquals(outer, error.getCause());
    }

    @Test
    public void testCheckExceptionNullMessageThenExpectedCause() {
        String sql = "UPDATE t SET x = 1";
        ExpectedErrors errors = new ExpectedErrors();
        errors.add("constraint violated");
        SQLQueryAdapter adapter = new SQLQueryAdapter(sql, errors);

        // Top-level exception has a null message, but the cause carries the expected error string
        Exception cause = new SQLException("constraint violated");
        Exception outer = new RuntimeException((String) null, cause);

        // Should not throw — the cause's message is expected
        assertDoesNotThrow(() -> adapter.checkException(outer));
    }

    @Test
    public void testCheckExceptionExpectedErrorReturnsNormally() {
        SQLQueryAdapter adapter = new SQLQueryAdapter("SELECT 1", ExpectedErrors.from("syntax error"));

        Exception e = new SQLException("syntax error near SELECT");
        assertDoesNotThrow(() -> adapter.checkException(e));
    }

    @Test
    public void testCheckExceptionUnexpectedErrorThrowsAssertionError() {
        SQLQueryAdapter adapter = new SQLQueryAdapter("DROP TABLE t", new ExpectedErrors());

        Exception e = new SQLException("table not found");
        assertThrows(AssertionError.class, () -> adapter.checkException(e));
    }
}
