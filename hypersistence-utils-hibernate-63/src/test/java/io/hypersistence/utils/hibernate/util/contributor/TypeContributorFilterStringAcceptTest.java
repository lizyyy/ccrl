package io.hypersistence.utils.hibernate.util.contributor;

import io.hypersistence.utils.hibernate.type.HibernateTypesContributor;
import org.hibernate.usertype.UserType;

import java.util.Properties;
import java.util.function.Predicate;

public class TypeContributorFilterStringAcceptTest extends TypeContributorEnableTest {

    @Override
    protected void additionalProperties(Properties properties) {
        properties.setProperty(
            HibernateTypesContributor.TYPES_CONTRIBUTOR_FILTER,
            AcceptAllPredicate.class.getName()
        );
    }

    public static class AcceptAllPredicate implements Predicate<UserType> {
        @Override
        public boolean test(UserType userType) {
            return true;
        }
    }
}
