package io.hypersistence.utils.hibernate.util.contributor;

import io.hypersistence.utils.hibernate.type.HibernateTypesContributor;
import org.hibernate.HibernateException;
import org.hibernate.usertype.UserType;
import org.junit.Test;

import java.util.Properties;
import java.util.function.Predicate;

import static org.junit.Assert.assertThrows;
import static org.junit.Assert.assertTrue;

public class TypeContributorFilterStringInstantiationTest extends TypeContributorEnableTest {

    @Override
    protected void additionalProperties(Properties properties) {
        properties.setProperty(
            HibernateTypesContributor.TYPES_CONTRIBUTOR_FILTER,
            AbstractFilterPredicate.class.getName()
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
        assertTrue(e.getMessage().contains(AbstractFilterPredicate.class.getName()));
        assertTrue(e.getMessage().contains("could not be instantiated"));
    }

    public static abstract class AbstractFilterPredicate implements Predicate<UserType> {
    }
}
