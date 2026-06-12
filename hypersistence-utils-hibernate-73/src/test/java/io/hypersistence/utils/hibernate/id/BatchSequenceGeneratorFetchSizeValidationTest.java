package io.hypersistence.utils.hibernate.id;

import io.hypersistence.utils.hibernate.util.AbstractTest;
import io.hypersistence.utils.test.providers.DataSourceProvider;
import io.hypersistence.utils.hibernate.util.providers.H2DataSourceProvider;
import jakarta.persistence.Entity;
import jakarta.persistence.Id;
import jakarta.persistence.Table;
import org.hibernate.MappingException;
import org.junit.Test;

import static org.junit.Assert.*;

/**
 * Tests that {@link BatchSequenceGenerator} rejects non-positive fetchSize
 * at configuration time with a clear error message.
 */
public class BatchSequenceGeneratorFetchSizeValidationTest extends AbstractTest {

    @Override
    protected Class<?>[] entities() {
        return new Class<?>[]{
            InvalidFetchSizePost.class
        };
    }

    @Override
    protected DataSourceProvider dataSourceProvider() {
        return new H2DataSourceProvider();
    }

    @Override
    public void init() {
        // Do not call super.init() — we test bootstrap failure manually.
    }

    @Override
    public void destroy() {
        // No-op: init() is overridden, nothing to clean up.
    }

    // ---- Unit tests for the shared validateFetchSize method ----

    @Test
    public void validateFetchSizeRejectsZero() {
        try {
            BatchSequenceGenerator.validateFetchSize(0);
            fail("Expected MappingException for fetchSize = 0");
        } catch (MappingException e) {
            assertTrue(
                "Error message should mention the invalid value, was: " + e.getMessage(),
                e.getMessage().contains("0")
            );
        }
    }

    @Test
    public void validateFetchSizeRejectsNegative() {
        try {
            BatchSequenceGenerator.validateFetchSize(-5);
            fail("Expected MappingException for fetchSize = -5");
        } catch (MappingException e) {
            assertTrue(
                "Error message should mention the invalid value, was: " + e.getMessage(),
                e.getMessage().contains("-5")
            );
        }
    }

    @Test
    public void validateFetchSizeAcceptsPositive() {
        // Should not throw for any positive value
        BatchSequenceGenerator.validateFetchSize(1);
        BatchSequenceGenerator.validateFetchSize(10);
        BatchSequenceGenerator.validateFetchSize(Integer.MAX_VALUE);
    }

    // ---- Integration test: annotation path ----

    @Test
    public void annotationWithZeroFetchSizeFailsAtBootstrap() {
        try {
            newEntityManagerFactory();
            fail("Expected MappingException when @BatchSequence has fetchSize = 0");
        } catch (Exception e) {
            // MappingException may be wrapped depending on Hibernate version
            Throwable cause = e;
            boolean found = false;
            while (cause != null) {
                if (cause instanceof MappingException
                        && cause.getMessage() != null
                        && cause.getMessage().contains("fetchSize must be positive")) {
                    found = true;
                    break;
                }
                cause = cause.getCause();
            }
            assertTrue(
                "Expected MappingException about positive fetchSize in cause chain, but got: " + e,
                found
            );
        }
    }

    @Entity(name = "InvalidFetchSizePost")
    @Table(name = "invalid_fetch_size_post")
    public static class InvalidFetchSizePost {

        @Id
        @BatchSequence(name = "SEQ_INVALID_FETCH_SIZE", fetchSize = 0)
        private Long id;

        private String title;
    }
}
