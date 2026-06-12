package io.hypersistence.utils.hibernate.util.contributor;

import io.hypersistence.utils.hibernate.type.HibernateTypesContributor;
import org.hibernate.HibernateException;
import org.junit.Test;

import java.util.Properties;

import static org.junit.Assert.assertEquals;
import static org.junit.Assert.assertThrows;

public class TypeContributorFilterStringClassNotFoundTest extends TypeContributorEnableTest {

    @Override
    protected void additionalProperties(Properties properties) {
        properties.setProperty(
            HibernateTypesContributor.TYPES_CONTRIBUTOR_FILTER,
            "com.nonexistent.SomeFilter"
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
        assertEquals(
            "The class [com.nonexistent.SomeFilter] provided via the [hypersistence.utils.types_contributor_filter] setting could not be found!",
            assertThrows(HibernateException.class, this::newEntityManagerFactory).getMessage()
        );
    }
}
