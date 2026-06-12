package io.hypersistence.utils.hibernate.type.interval;

import io.hypersistence.utils.hibernate.type.model.BaseEntity;
import io.hypersistence.utils.hibernate.util.AbstractPostgreSQLIntegrationTest;
import jakarta.persistence.Column;
import jakarta.persistence.Entity;
import org.hibernate.annotations.Type;
import org.junit.Test;

import java.time.Period;

import static org.junit.Assert.assertEquals;

/**
 * Tests for {@see PostgreSQLIntervalType} Hibernate type.
 *
 * @author Jan-Willem Gmelig Meyling
 */
public class PostgreSQLPeriodTypeTest extends AbstractPostgreSQLIntegrationTest {

    @Override
    protected Class<?>[] entities() {
        return new Class[]{WorkShift.class};
    }

    @Test
    public void test() {
        Period duration = Period.of(1, 2, 3);

        doInJPA(entityManager -> {
            WorkShift intervalEntity = new WorkShift();
            intervalEntity.setId(1L);
            intervalEntity.setDuration(duration);

            entityManager.persist(intervalEntity);
        });

        doInJPA(entityManager -> {
            WorkShift result = entityManager.find(WorkShift.class, 1L);
            assertEquals(duration, result.getDuration());
        });
    }

    @Test
    public void testNegativePeriod() {
        persistAndAssert(2L, Period.of(-1, -2, -3), Period.of(-1, -2, -3));
    }

    @Test
    public void testMixedSignPeriod() {
        Period input = Period.of(1, -2, 3);
        persistAndAssert(3L, input, input.normalized());
    }

    @Test
    public void testMixedSignNegativeYears() {
        Period input = Period.of(-1, 2, -3);
        persistAndAssert(4L, input, input.normalized());
    }

    @Test
    public void testZeroPeriod() {
        persistAndAssert(5L, Period.ZERO, Period.ZERO);
    }

    @Test
    public void testOverflowMonths() {
        Period input = Period.of(0, 25, 0);
        persistAndAssert(6L, input, input.normalized());
    }

    @Test
    public void testNegativeOverflowMonths() {
        Period input = Period.of(0, -25, 0);
        persistAndAssert(7L, input, input.normalized());
    }

    @Test
    public void testNegativeDaysOnly() {
        persistAndAssert(8L, Period.of(0, 0, -5), Period.of(0, 0, -5));
    }

    private void persistAndAssert(Long id, Period input, Period expected) {
        doInJPA(entityManager -> {
            WorkShift entity = new WorkShift();
            entity.setId(id);
            entity.setDuration(input);
            entityManager.persist(entity);
        });

        doInJPA(entityManager -> {
            WorkShift result = entityManager.find(WorkShift.class, id);
            assertEquals(expected, result.getDuration());
        });
    }

    @Entity(name = "WorkShift")
    public static class WorkShift extends BaseEntity {

        @Type(PostgreSQLPeriodType.class)
        @Column(columnDefinition = "interval")
        private Period duration;

        public Period getDuration() {
            return duration;
        }

        public void setDuration(Period duration) {
            this.duration = duration;
        }
    }
}
