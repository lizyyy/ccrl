package io.hypersistence.utils.hibernate.type.range;

import io.hypersistence.utils.hibernate.util.AbstractPostgreSQLIntegrationTest;
import jakarta.persistence.Column;
import jakarta.persistence.Entity;
import jakarta.persistence.GeneratedValue;
import jakarta.persistence.Id;
import jakarta.persistence.Table;
import org.hibernate.annotations.Type;
import org.junit.Test;

import java.time.ZoneId;
import java.time.ZoneOffset;
import java.time.ZonedDateTime;

import static org.junit.Assert.assertEquals;

public class PostgreSQLRangeTypeTzRoundTripTest extends AbstractPostgreSQLIntegrationTest {

    @Override
    protected Class<?>[] entities() {
        return new Class[]{
            Restriction.class
        };
    }

    @Test
    public void testNonUtcOffsetRoundTrip() {
        ZonedDateTime lower = ZonedDateTime.of(2020, 6, 15, 10, 30, 0, 0, ZoneOffset.ofHoursMinutes(5, 30));
        ZonedDateTime upper = ZonedDateTime.of(2020, 12, 15, 10, 30, 0, 0, ZoneOffset.ofHoursMinutes(5, 30));
        Range<ZonedDateTime> original = Range.closed(lower, upper);

        Restriction saved = doInJPA(entityManager -> {
            Restriction r = new Restriction();
            r.setRangeZonedDateTime(original);
            entityManager.persist(r);
            return r;
        });

        doInJPA(entityManager -> {
            Restriction r = entityManager.find(Restriction.class, saved.getId());
            Range<ZonedDateTime> loaded = r.getRangeZonedDateTime();

            assertEquals(original.lower().toInstant(), loaded.lower().toInstant());
            assertEquals(original.upper().toInstant(), loaded.upper().toInstant());
        });
    }

    @Test
    public void testLargePositiveOffsetRoundTrip() {
        ZonedDateTime lower = ZonedDateTime.of(2020, 3, 1, 8, 0, 0, 0, ZoneOffset.ofHours(12));
        ZonedDateTime upper = ZonedDateTime.of(2020, 9, 1, 8, 0, 0, 0, ZoneOffset.ofHours(12));
        Range<ZonedDateTime> original = Range.closed(lower, upper);

        Restriction saved = doInJPA(entityManager -> {
            Restriction r = new Restriction();
            r.setRangeZonedDateTime(original);
            entityManager.persist(r);
            return r;
        });

        doInJPA(entityManager -> {
            Restriction r = entityManager.find(Restriction.class, saved.getId());
            Range<ZonedDateTime> loaded = r.getRangeZonedDateTime();

            assertEquals(original.lower().toInstant(), loaded.lower().toInstant());
            assertEquals(original.upper().toInstant(), loaded.upper().toInstant());
        });
    }

    @Test
    public void testNegativeOffsetRoundTrip() {
        ZonedDateTime lower = ZonedDateTime.of(2020, 1, 15, 9, 0, 0, 0, ZoneOffset.ofHours(-8));
        ZonedDateTime upper = ZonedDateTime.of(2020, 7, 15, 9, 0, 0, 0, ZoneOffset.ofHours(-8));
        Range<ZonedDateTime> original = Range.closed(lower, upper);

        Restriction saved = doInJPA(entityManager -> {
            Restriction r = new Restriction();
            r.setRangeZonedDateTime(original);
            entityManager.persist(r);
            return r;
        });

        doInJPA(entityManager -> {
            Restriction r = entityManager.find(Restriction.class, saved.getId());
            Range<ZonedDateTime> loaded = r.getRangeZonedDateTime();

            assertEquals(original.lower().toInstant(), loaded.lower().toInstant());
            assertEquals(original.upper().toInstant(), loaded.upper().toInstant());
        });
    }

    @Test
    public void testDstCrossingBoundaryParsedCorrectly() {
        Range<ZonedDateTime> range = Range.zonedDateTimeRange(
            "[\"2018-01-15 10:00:00-05\",\"2018-06-15 10:00:00-04\")"
        );

        assertEquals(
            ZonedDateTime.of(2018, 1, 15, 10, 0, 0, 0, ZoneOffset.ofHours(-5)).toInstant(),
            range.lower().toInstant()
        );
        assertEquals(
            ZonedDateTime.of(2018, 6, 15, 10, 0, 0, 0, ZoneOffset.ofHours(-4)).toInstant(),
            range.upper().toInstant()
        );
    }

    @Test
    public void testDstCrossingNamedZoneRoundTrip() {
        ZoneId nz = ZoneId.of("Pacific/Auckland");
        ZonedDateTime lower = ZonedDateTime.of(2020, 3, 15, 12, 0, 0, 0, nz);
        ZonedDateTime upper = ZonedDateTime.of(2020, 9, 15, 12, 0, 0, 0, nz);
        Range<ZonedDateTime> original = Range.closed(lower, upper);

        Restriction saved = doInJPA(entityManager -> {
            Restriction r = new Restriction();
            r.setRangeZonedDateTime(original);
            entityManager.persist(r);
            return r;
        });

        doInJPA(entityManager -> {
            Restriction r = entityManager.find(Restriction.class, saved.getId());
            Range<ZonedDateTime> loaded = r.getRangeZonedDateTime();

            assertEquals(original.lower().toInstant(), loaded.lower().toInstant());
            assertEquals(original.upper().toInstant(), loaded.upper().toInstant());
        });
    }

    @Test(expected = IllegalArgumentException.class)
    public void testGenuinelyMismatchedOffsetsRejected() {
        Range.zonedDateTimeRange(
            "[\"2020-06-15 10:00:00+05:30\",\"2020-12-15 10:00:00+01\")"
        );
    }

    @Entity(name = "TzRoundTripRestriction")
    @Table(name = "tz_round_trip_restriction")
    public static class Restriction {

        @Id
        @GeneratedValue
        private Long id;

        @Type(PostgreSQLRangeType.class)
        @Column(name = "r_tstzrange", columnDefinition = "tstzrange")
        private Range<ZonedDateTime> rangeZonedDateTime;

        public Long getId() {
            return id;
        }

        public Range<ZonedDateTime> getRangeZonedDateTime() {
            return rangeZonedDateTime;
        }

        public void setRangeZonedDateTime(Range<ZonedDateTime> rangeZonedDateTime) {
            this.rangeZonedDateTime = rangeZonedDateTime;
        }
    }
}
