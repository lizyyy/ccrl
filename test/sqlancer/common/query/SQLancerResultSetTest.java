package sqlancer.common.query;

import static org.junit.jupiter.api.Assertions.assertDoesNotThrow;
import static org.junit.jupiter.api.Assertions.assertThrows;
import static org.junit.jupiter.api.Assertions.assertTrue;

import java.lang.reflect.Proxy;
import java.sql.ResultSet;
import java.sql.Statement;
import java.util.concurrent.atomic.AtomicBoolean;

import org.junit.jupiter.api.Test;

public class SQLancerResultSetTest {

    private static ResultSet createMockResultSet(AtomicBoolean rsClosed, AtomicBoolean stmtClosed) {
        Statement stmt = (Statement) Proxy.newProxyInstance(Statement.class.getClassLoader(),
                new Class<?>[] { Statement.class }, (proxy, method, args) -> {
                    if ("close".equals(method.getName())) {
                        stmtClosed.set(true);
                    }
                    return null;
                });

        return (ResultSet) Proxy.newProxyInstance(ResultSet.class.getClassLoader(),
                new Class<?>[] { ResultSet.class }, (proxy, method, args) -> {
                    if ("close".equals(method.getName())) {
                        rsClosed.set(true);
                        return null;
                    }
                    if ("getStatement".equals(method.getName())) {
                        return stmt;
                    }
                    if ("isClosed".equals(method.getName())) {
                        return rsClosed.get();
                    }
                    return null;
                });
    }

    @Test
    public void testCloseReleasesJdbcWhenEpilogueThrows() {
        AtomicBoolean rsClosed = new AtomicBoolean();
        AtomicBoolean stmtClosed = new AtomicBoolean();
        SQLancerResultSet srs = new SQLancerResultSet(createMockResultSet(rsClosed, stmtClosed));
        srs.registerEpilogue(() -> {
            throw new RuntimeException("epilogue failure");
        });

        assertThrows(RuntimeException.class, srs::close);
        assertTrue(stmtClosed.get(), "Statement must be closed even when epilogue throws");
        assertTrue(rsClosed.get(), "ResultSet must be closed even when epilogue throws");
    }

    @Test
    public void testCloseReleasesJdbcWithoutEpilogue() {
        AtomicBoolean rsClosed = new AtomicBoolean();
        AtomicBoolean stmtClosed = new AtomicBoolean();
        SQLancerResultSet srs = new SQLancerResultSet(createMockResultSet(rsClosed, stmtClosed));

        assertDoesNotThrow(srs::close);
        assertTrue(stmtClosed.get());
        assertTrue(rsClosed.get());
    }

    @Test
    public void testEpilogueRunsBeforeJdbcClose() {
        AtomicBoolean rsClosed = new AtomicBoolean();
        AtomicBoolean stmtClosed = new AtomicBoolean();
        AtomicBoolean epilogueRan = new AtomicBoolean();
        SQLancerResultSet srs = new SQLancerResultSet(createMockResultSet(rsClosed, stmtClosed));
        srs.registerEpilogue(() -> epilogueRan.set(true));

        srs.close();
        assertTrue(epilogueRan.get());
        assertTrue(stmtClosed.get());
        assertTrue(rsClosed.get());
    }
}
