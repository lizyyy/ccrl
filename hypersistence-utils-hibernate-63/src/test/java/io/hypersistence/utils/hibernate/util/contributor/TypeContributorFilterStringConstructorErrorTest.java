package io.hypersistence.utils.hibernate.util.contributor;

import io.hypersistence.utils.hibernate.type.HibernateTypesContributor;
import org.hibernate.HibernateException;
import org.hibernate.usertype.UserType;
import org.junit.Test;

import java.util.Properties;
import java.util.function.Predicate;

import static org.junit.Assert.assertEquals;
import static org.junit.Assert.assertThrows;

public class TypeContributorFilterStringConstructorErrorTest extends TypeContributorEnableTest {

    @Override
    protected void additionalProperties(Properties properties) {
        properties.setProperty(
            HibernateTypesContributor.TYPES_CONTRIBUTOR_FILTER,
            NoDefaultConstructorPredicate.class.getName()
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
            String.format(
                "The class [%s] provided via the [hypersistence.utils.types_contributor_filter] setting could not be instantiated!",
                NoDefaultConstructorPredicate.class.getName()
            ),
            assertThrows(HibernateException.class, this::newEntityManagerFactory).getMessage()
        );
    }

    public static class NoDefaultConstructorPredicate implements Predicate<UserType> {

        public NoDefaultConstructorPredicate(String requiredArgument) {
        }

        @Override
        public boolean test(UserType userType) {
            return true;
        }
    }
}
