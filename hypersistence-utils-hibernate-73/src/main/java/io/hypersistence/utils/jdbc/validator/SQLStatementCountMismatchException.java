package io.hypersistence.utils.jdbc.validator;

import net.ttddyy.dsproxy.QueryCount;

/**
 * SQLStatementCountMismatchException - Thrown whenever there is a mismatch between
 * the expected statements count and the ones being executed.
 *
 * @author Vlad Mihalcea
 * @since 3.0.2
 */
public class SQLStatementCountMismatchException extends AssertionError {

    private final long expected;
    private final long recorded;

    public SQLStatementCountMismatchException(
            StatementType statementType,
            long expected,
            long recorded,
            QueryCount queryCount) {
        super(statementType.toString(expected, recorded) + "\n" + formatCounts(queryCount));
        this.expected = expected;
        this.recorded = recorded;
    }

    private static String formatCounts(QueryCount queryCount) {
        return String.format(
            "Recorded SQL statement counts: select=%d, insert=%d, update=%d, delete=%d, total=%d",
            queryCount.getSelect(),
            queryCount.getInsert(),
            queryCount.getUpdate(),
            queryCount.getDelete(),
            queryCount.getTotal()
        );
    }

    public long getExpected() {
        return expected;
    }

    public long getRecorded() {
        return recorded;
    }
}
