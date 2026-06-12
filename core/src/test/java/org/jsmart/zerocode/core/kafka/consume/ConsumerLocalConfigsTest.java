package org.jsmart.zerocode.core.kafka.consume;

import org.junit.Test;

import static org.hamcrest.MatcherAssert.assertThat;
import static org.hamcrest.core.Is.is;
import static org.hamcrest.core.IsNot.not;
import static org.junit.Assert.assertNotEquals;

public class ConsumerLocalConfigsTest {

    @Test
    public void testSeekTimestamp_equalWhenSameValues() {
        SeekTimestamp a = new SeekTimestamp("2024-01-29T19:35:21", "yyyy-MM-dd'T'HH:mm:ss");
        SeekTimestamp b = new SeekTimestamp("2024-01-29T19:35:21", "yyyy-MM-dd'T'HH:mm:ss");
        assertThat(a, is(b));
        assertThat(a.hashCode(), is(b.hashCode()));
    }

    @Test
    public void testSeekTimestamp_notEqualWhenDifferentTimestamp() {
        SeekTimestamp a = new SeekTimestamp("2024-01-29T19:35:21", "yyyy-MM-dd'T'HH:mm:ss");
        SeekTimestamp b = new SeekTimestamp("2025-06-01T00:00:00", "yyyy-MM-dd'T'HH:mm:ss");
        assertThat(a, is(not(b)));
    }

    @Test
    public void testSeekTimestamp_notEqualWhenDifferentFormat() {
        SeekTimestamp a = new SeekTimestamp("2024-01-29T19:35:21", "yyyy-MM-dd'T'HH:mm:ss");
        SeekTimestamp b = new SeekTimestamp("2024-01-29T19:35:21", "yyyy-MM-dd");
        assertThat(a, is(not(b)));
    }

    @Test
    public void testConfigs_differentSeekTimestamp_notEqual() {
        ConsumerLocalConfigs config1 = new ConsumerLocalConfigs(
                "RAW", "RAW:/target/ttt", true, null, true, 3, 50L,
                false, null, null, null,
                new SeekTimestamp("2024-01-29T19:35:21", "yyyy-MM-dd'T'HH:mm:ss"));

        ConsumerLocalConfigs config2 = new ConsumerLocalConfigs(
                "RAW", "RAW:/target/ttt", true, null, true, 3, 50L,
                false, null, null, null,
                new SeekTimestamp("2025-06-01T00:00:00", "yyyy-MM-dd'T'HH:mm:ss"));

        assertThat(config1, is(not(config2)));
        assertNotEquals(config1.hashCode(), config2.hashCode());
    }

    @Test
    public void testConfigs_sameSeekTimestamp_equal() {
        ConsumerLocalConfigs config1 = new ConsumerLocalConfigs(
                "RAW", "RAW:/target/ttt", true, null, true, 3, 50L,
                false, null, null, null,
                new SeekTimestamp("2024-01-29T19:35:21", "yyyy-MM-dd'T'HH:mm:ss"));

        ConsumerLocalConfigs config2 = new ConsumerLocalConfigs(
                "RAW", "RAW:/target/ttt", true, null, true, 3, 50L,
                false, null, null, null,
                new SeekTimestamp("2024-01-29T19:35:21", "yyyy-MM-dd'T'HH:mm:ss"));

        assertThat(config1, is(config2));
        assertThat(config1.hashCode(), is(config2.hashCode()));
    }

    @Test
    public void testConfigs_oneWithSeekTimestampOneWithout_notEqual() {
        ConsumerLocalConfigs config1 = new ConsumerLocalConfigs(
                "RAW", "RAW:/target/ttt", true, null, true, 3, 50L,
                false, null, null, null,
                new SeekTimestamp("2024-01-29T19:35:21", "yyyy-MM-dd'T'HH:mm:ss"));

        ConsumerLocalConfigs config2 = new ConsumerLocalConfigs(
                "RAW", "RAW:/target/ttt", true, null, true, 3, 50L,
                false, null, null, null, null);

        assertThat(config1, is(not(config2)));
    }

    @Test
    public void testConfigs_differentSeekEpoch_notEqual() {
        ConsumerLocalConfigs config1 = new ConsumerLocalConfigs(
                "RAW", "RAW:/target/ttt", true, null, true, 3, 50L,
                false, null, null, "1706940293669", null);

        ConsumerLocalConfigs config2 = new ConsumerLocalConfigs(
                "RAW", "RAW:/target/ttt", true, null, true, 3, 50L,
                false, null, null, "9999999999999", null);

        assertNotEquals(config1.hashCode(), config2.hashCode());
    }
}
