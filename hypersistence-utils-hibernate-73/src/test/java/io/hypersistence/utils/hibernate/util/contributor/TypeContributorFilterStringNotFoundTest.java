package io.hypersistence.utils.hibernate.util.contributor;

import io.hypersistence.utils.hibernate.type.HibernateTypesContributor;
import org.hibernate.HibernateException;
import org.junit.Test;

import java.util.Properties;

import static org.junit.Assert.assertThrows;
import static org.junit.Assert.assertTrue;

public class TypeContributorFilterStringNotFoundTest extends TypeContributorEnableTest {

    @Override
    protected void additionalProperties(Properties properties) {
        properties.setProperty(
            HibernateTypesContributor.TYPES_CONTRIBUTOR_FILTER,
            "com.example.NonExistentFilterClass"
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
        assertTrue(e.getMessage().contains("com.example.NonExistentFilterClass"));
        assertTrue(e.getMessage().contains("was not found"));
    }
}
