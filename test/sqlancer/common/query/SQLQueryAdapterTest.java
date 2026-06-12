package sqlancer.common.query;

import static org.junit.jupiter.api.Assertions.assertDoesNotThrow;
import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertFalse;
import static org.junit.jupiter.api.Assertions.assertThrows;

import java.sql.SQLException;

import org.junit.jupiter.api.Test;

public class SQLQueryAdapterTest {

    @Test
    public void testExpectedErrorsHandlesNullMessage() {
        ExpectedErrors errors = ExpectedErrors.from("some error");
        assertFalse(errors.errorIsExpected(null));
    }

    @Test
    public void testCheckExceptionWithNullMessagePreservesQuery() {
        String sql = "SELECT * FROM t0;";
        SQLQueryAdapter adapter = new SQLQueryAdapter(sql, ExpectedErrors.from("timeout"));

        SQLException nullMsgException = new SQLException((String) null);

        AssertionError err = assertThrows(AssertionError.class, () -> adapter.checkException(nullMsgException));
        assertEquals(sql, err.getMessage());
        assertEquals(nullMsgException, err.getCause());
    }

    @Test
    public void testCheckExceptionWithNullMessageInCauseChain() {
        String sql = "INSERT INTO t0 VALUES(1);";
        SQLQueryAdapter adapter = new SQLQueryAdapter(sql, ExpectedErrors.from("timeout"));

        SQLException root = new SQLException((String) null);
        SQLException wrapper = new SQLException("wrapper", root);

        assertDoesNotThrow(() -> {
            // "wrapper" is not in expected errors, and root has null message —
            // should throw AssertionError, not IllegalArgumentException
            try {
                adapter.checkException(wrapper);
            } catch (AssertionError e) {
                assertEquals(sql, e.getMessage());
                return;
            }
            throw new AssertionError("expected AssertionError from checkException");
        });
    }
}
