package sqlancer.common.query;

import org.junit.jupiter.api.Test;

import java.lang.reflect.Proxy;
import java.sql.ResultSet;
import java.sql.Statement;
import java.util.concurrent.atomic.AtomicBoolean;

import static org.junit.jupiter.api.Assertions.assertFalse;
import static org.junit.jupiter.api.Assertions.assertThrows;
import static org.junit.jupiter.api.Assertions.assertTrue;

public class SQLancerResultSetTest {

    private static class MockTracker {
        final AtomicBoolean statementClosed = new AtomicBoolean(false);
        final AtomicBoolean resultSetClosed = new AtomicBoolean(false);
    }

    private static ResultSet createMockResultSet(MockTracker tracker) {
        Statement mockStatement = (Statement) Proxy.newProxyInstance(
                Statement.class.getClassLoader(),
                new Class<?>[] { Statement.class },
                (proxy, method, args) -> {
                    if ("close".equals(method.getName())) {
                        tracker.statementClosed.set(true);
                        return null;
                    }
                    if ("isClosed".equals(method.getName())) {
                        return tracker.statementClosed.get();
                    }
                    return null;
                });

        return (ResultSet) Proxy.newProxyInstance(
                ResultSet.class.getClassLoader(),
                new Class<?>[] { ResultSet.class },
                (proxy, method, args) -> {
                    switch (method.getName()) {
                    case "getStatement":
                        return mockStatement;
                    case "close":
                        tracker.resultSetClosed.set(true);
                        return null;
                    case "isClosed":
                        return tracker.resultSetClosed.get();
                    default:
                        return null;
                    }
                });
    }

    @Test
    public void testCloseWithoutEpilogueClosesJdbcResources() throws Exception {
        MockTracker tracker = new MockTracker();
        SQLancerResultSet resultSet = new SQLancerResultSet(createMockResultSet(tracker));

        assertFalse(tracker.statementClosed.get());
        assertFalse(tracker.resultSetClosed.get());

        resultSet.close();

        assertTrue(tracker.statementClosed.get(), "Statement must be closed");
        assertTrue(tracker.resultSetClosed.get(), "ResultSet must be closed");
    }

    @Test
    public void testCloseWithSuccessfulEpilogueClosesJdbcResources() throws Exception {
        MockTracker tracker = new MockTracker();
        SQLancerResultSet resultSet = new SQLancerResultSet(createMockResultSet(tracker));

        AtomicBoolean epilogueRan = new AtomicBoolean(false);
        resultSet.registerEpilogue(() -> epilogueRan.set(true));

        resultSet.close();

        assertTrue(epilogueRan.get(), "Epilogue must have been executed");
        assertTrue(tracker.statementClosed.get(), "Statement must be closed");
        assertTrue(tracker.resultSetClosed.get(), "ResultSet must be closed");
    }

    @Test
    public void testCloseWithThrowingEpilogueStillClosesJdbcResources() throws Exception {
        MockTracker tracker = new MockTracker();
        SQLancerResultSet resultSet = new SQLancerResultSet(createMockResultSet(tracker));

        resultSet.registerEpilogue(() -> {
            throw new RuntimeException("epilogue failure");
        });

        RuntimeException thrown = assertThrows(RuntimeException.class, resultSet::close);
        assertTrue(thrown.getMessage().contains("epilogue failure"),
                "The epilogue exception must propagate");

        assertTrue(tracker.statementClosed.get(),
                "Statement must be closed even when epilogue throws");
        assertTrue(tracker.resultSetClosed.get(),
                "ResultSet must be closed even when epilogue throws");
    }

    @Test
    public void testCloseWithNullResultSetFieldDoesNotSwallowEpilogue() throws Exception {
        MockTracker tracker = new MockTracker();
        SQLancerResultSet resultSet = new SQLancerResultSet(createMockResultSet(tracker));

        AtomicBoolean epilogueRan = new AtomicBoolean(false);
        resultSet.registerEpilogue(() -> {
            epilogueRan.set(true);
            throw new IllegalStateException("boom");
        });

        assertThrows(IllegalStateException.class, resultSet::close);
        assertTrue(epilogueRan.get(), "Epilogue must have been executed before the exception");
        assertTrue(tracker.statementClosed.get(),
                "Statement must be closed even when epilogue throws");
        assertTrue(tracker.resultSetClosed.get(),
                "ResultSet must be closed even when epilogue throws");
    }
}
