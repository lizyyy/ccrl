package io.hypersistence.utils.hibernate.util.contributor;

import io.hypersistence.utils.hibernate.type.HibernateTypesContributor;
import org.hibernate.HibernateException;
import org.junit.Test;

import java.util.Properties;

import static org.junit.Assert.assertThrows;
import static org.junit.Assert.assertTrue;

public class TypeContributorFilterStringTypeMismatchTest extends TypeContributorEnableTest {

    @Override
    protected void additionalProperties(Properties properties) {
        properties.setProperty(
            HibernateTypesContributor.TYPES_CONTRIBUTOR_FILTER,
            String.class.getName()
        );
    }

    @Override
    public void init() {
    }

    @Override
    public void destroy() {
    }

    @Test
    public void test() {
        HibernateException e = assertThrows(HibernateException.class, this::newEntityManagerFactory);
        assertTrue(e.getMessage().contains("java.lang.String"));
        assertTrue(e.getMessage().contains("does not implement java.util.function.Predicate"));
    }
}
