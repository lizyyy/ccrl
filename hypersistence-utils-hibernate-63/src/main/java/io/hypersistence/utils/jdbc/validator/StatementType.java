package io.hypersistence.utils.jdbc.validator;

import net.ttddyy.dsproxy.QueryCount;
import net.ttddyy.dsproxy.QueryCountHolder;

/**
 * StatementType - The type of statements that got validated.
 *
 * @author Vlad Mihalcea
 * @since 3.0.2
 */
enum StatementType {
    SELECT {
        @Override
        protected long countFrom(QueryCount queryCount) {
            return queryCount.getSelect();
        }
    },
    INSERT {
        @Override
        protected long countFrom(QueryCount queryCount) {
            return queryCount.getInsert();
        }
    },
    UPDATE {
        @Override
        protected long countFrom(QueryCount queryCount) {
            return queryCount.getUpdate();
        }
    },
    DELETE {
        @Override
        protected long countFrom(QueryCount queryCount) {
            return queryCount.getDelete();
        }
    },
    TOTAL {
        @Override
        protected long countFrom(QueryCount queryCount) {
            return queryCount.getTotal();
        }

        @Override
        protected String toString(long expectedCount, long recordedCount) {
            return String.format(
                "Expected a total of [%d] statement(s) but recorded [%d] instead!",
                expectedCount,
                recordedCount
            );
        }
    };

    protected abstract long countFrom(QueryCount queryCount);

    protected String toString(long expectedCount, long recordedCount) {
        return String.format(
            "Expected [%d] %s statement%s but recorded [%d] instead!",
            expectedCount,
            name(),
            expectedCount > 1 ? "s" : "",
            recordedCount
        );
    }

    /**
     * Validate if the expected statements match the record ones.
     *
     * @param expectedCount expected SQL statements
     */
    void validate(long expectedCount) {
        QueryCount queryCount = QueryCountHolder.getGrandTotal();
        long recordedCount = countFrom(queryCount);
        if (expectedCount != recordedCount) {
            throw new SQLStatementCountMismatchException(
                this,
                expectedCount,
                recordedCount,
                queryCount
            );
        }
    }
}
