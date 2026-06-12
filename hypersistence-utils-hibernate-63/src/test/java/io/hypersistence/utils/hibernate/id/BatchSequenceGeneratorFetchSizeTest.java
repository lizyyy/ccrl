package io.hypersistence.utils.hibernate.id;

import io.hypersistence.utils.hibernate.util.AbstractTest;
import io.hypersistence.utils.test.providers.DataSourceProvider;
import io.hypersistence.utils.hibernate.util.providers.H2DataSourceProvider;
import jakarta.persistence.*;
import org.hibernate.MappingException;
import org.hibernate.annotations.GenericGenerator;
import org.hibernate.annotations.Parameter;
import org.hibernate.cfg.AvailableSettings;
import org.junit.Test;

import java.util.List;
import java.util.Properties;

import static org.junit.Assert.*;

public class BatchSequenceGeneratorFetchSizeTest extends AbstractTest {

    private static final int VALID_FETCH_SIZE = 5;

    private Class<?>[] entityClasses;

    @Override
    public void init() {
    }

    @Override
    public void destroy() {
    }

    @Override
    protected Class<?>[] entities() {
        return entityClasses;
    }

    @Override
    protected DataSourceProvider dataSourceProvider() {
        return new H2DataSourceProvider();
    }

    @Override
    protected void additionalProperties(Properties properties) {
        properties.put(AvailableSettings.BATCH_VERSIONED_DATA, true);
        properties.put(AvailableSettings.STATEMENT_BATCH_SIZE, VALID_FETCH_SIZE);
        properties.put(AvailableSettings.ORDER_UPDATES, true);
        properties.put(AvailableSettings.ORDER_INSERTS, true);
    }

    @Test
    public void testAnnotationZeroFetchSizeFailsAtConfigTime() {
        entityClasses = new Class<?>[]{PostZeroFetchSize.class};
        try {
            newEntityManagerFactory();
            fail("Expected MappingException for fetchSize=0");
        } catch (Exception e) {
            assertFetchSizeException(e);
        }
    }

    @Test
    public void testAnnotationNegativeFetchSizeFailsAtConfigTime() {
        entityClasses = new Class<?>[]{PostNegativeFetchSize.class};
        try {
            newEntityManagerFactory();
            fail("Expected MappingException for fetchSize=-1");
        } catch (Exception e) {
            assertFetchSizeException(e);
        }
    }

    @SuppressWarnings("deprecation")
    @Test
    public void testLegacyZeroFetchSizeFailsAtConfigTime() {
        entityClasses = new Class<?>[]{PostLegacyZeroFetchSize.class};
        try {
            newEntityManagerFactory();
            fail("Expected MappingException for legacy fetch_size=0");
        } catch (Exception e) {
            assertFetchSizeException(e);
        }
    }

    @Test
    public void testValidFetchSizeWorks() {
        entityClasses = new Class<?>[]{PostValidFetchSize.class};
        EntityManagerFactory entityManagerFactory = newEntityManagerFactory();
        try {
            EntityManager em = entityManagerFactory.createEntityManager();
            em.getTransaction().begin();
            for (int i = 0; i < VALID_FETCH_SIZE; i++) {
                PostValidFetchSize post = new PostValidFetchSize();
                post.setTitle("Post " + i);
                em.persist(post);
            }
            em.getTransaction().commit();

            em.getTransaction().begin();
            List<PostValidFetchSize> posts = em.createQuery(
                "SELECT p FROM PostValidFetchSize p", PostValidFetchSize.class
            ).getResultList();
            assertEquals(VALID_FETCH_SIZE, posts.size());
            em.getTransaction().rollback();
            em.close();
        } finally {
            entityManagerFactory.close();
        }
    }

    private void assertFetchSizeException(Exception e) {
        Throwable cause = e;
        while (cause != null) {
            if (cause instanceof MappingException
                && cause.getMessage().contains("fetch size must be positive")) {
                return;
            }
            cause = cause.getCause();
        }
        fail("Expected MappingException with 'fetch size must be positive' in cause chain, got: " + e);
    }

    @Entity(name = "PostZeroFetchSize")
    @Table(name = "post_zero_fs")
    public static class PostZeroFetchSize {
        @Id
        @BatchSequence(name = "SEQ_ZERO_FS", fetchSize = 0)
        private Long id;

        private String title;

        public Long getId() { return id; }
        public void setId(Long id) { this.id = id; }
        public String getTitle() { return title; }
        public void setTitle(String title) { this.title = title; }
    }

    @Entity(name = "PostNegativeFetchSize")
    @Table(name = "post_neg_fs")
    public static class PostNegativeFetchSize {
        @Id
        @BatchSequence(name = "SEQ_NEG_FS", fetchSize = -1)
        private Long id;

        private String title;

        public Long getId() { return id; }
        public void setId(Long id) { this.id = id; }
        public String getTitle() { return title; }
        public void setTitle(String title) { this.title = title; }
    }

    @SuppressWarnings("deprecation")
    @Entity(name = "PostLegacyZeroFetchSize")
    @Table(name = "post_legacy_zero_fs")
    public static class PostLegacyZeroFetchSize {
        @Id
        @GeneratedValue(generator = "legacy_zero_seq")
        @GenericGenerator(
            name = "legacy_zero_seq",
            strategy = "io.hypersistence.utils.hibernate.id.BatchSequenceGenerator",
            parameters = {
                @Parameter(name = "sequence", value = "SEQ_LEGACY_ZERO_FS"),
                @Parameter(name = "fetch_size", value = "0")
            }
        )
        private Long id;

        private String title;

        public Long getId() { return id; }
        public void setId(Long id) { this.id = id; }
        public String getTitle() { return title; }
        public void setTitle(String title) { this.title = title; }
    }

    @Entity(name = "PostValidFetchSize")
    @Table(name = "post_valid_fs")
    public static class PostValidFetchSize {
        @Id
        @BatchSequence(name = "SEQ_VALID_FS", fetchSize = VALID_FETCH_SIZE)
        private Long id;

        private String title;

        public Long getId() { return id; }
        public void setId(Long id) { this.id = id; }
        public String getTitle() { return title; }
        public void setTitle(String title) { this.title = title; }
    }
}
