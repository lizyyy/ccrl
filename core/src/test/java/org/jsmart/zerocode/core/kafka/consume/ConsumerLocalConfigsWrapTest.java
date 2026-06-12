package org.jsmart.zerocode.core.kafka.consume;

import com.fasterxml.jackson.databind.ObjectMapper;
import com.fasterxml.jackson.databind.exc.UnrecognizedPropertyException;
import org.jsmart.zerocode.core.di.provider.ObjectMapperProvider;
import org.junit.Test;

import java.io.IOException;

import static org.hamcrest.MatcherAssert.assertThat;
import static org.hamcrest.core.Is.is;
import static org.hamcrest.core.IsNot.not;
import static org.skyscreamer.jsonassert.JSONAssert.assertEquals;
import static org.skyscreamer.jsonassert.JSONCompareMode.LENIENT;

public class ConsumerLocalConfigsWrapTest {
    ObjectMapper objectMapper = new ObjectMapperProvider().get();

    @Test
    public void testSerDeser_seekEpoch() throws IOException {
        ConsumerLocalConfigsWrap javaObject = new ConsumerLocalConfigsWrap(
                new ConsumerLocalConfigs("RAW",
                        "RAW:/target/ttt",
                        true,
                        null,
                        true,
                        3,
                        50L,
                        false,
                        "$.JSON.Path",
                        null,
                        "1706940293669",
                        null));
        ObjectMapper objectMapper = new ObjectMapperProvider().get();

        String json = objectMapper.writeValueAsString(javaObject);
        assertEquals("{\n" +
                        "    \"consumerLocalConfigs\":\n" +
                        "    {\n" +
                        "        \"recordType\": \"RAW\",\n" +
                        "        \"fileDumpTo\": \"RAW:/target/ttt\",\n" +
                        "        \"commitAsync\": true,\n" +
                        "        \"showRecordsConsumed\": true,\n" +
                        "        \"maxNoOfRetryPollsOrTimeouts\": 3,\n" +
                        "        \"pollingTime\": 50,\n" +
                        "        \"cacheByTopic\": false,\n" +
                        "        \"filterByJsonPath\": \"$.JSON.Path\",\n" +
                        "        \"seekEpoch\": \"1706940293669\"\n" +
                        "    }\n" +
                        "}",
                json, LENIENT);

        ConsumerLocalConfigsWrap javaPojo = objectMapper.readValue(json, ConsumerLocalConfigsWrap.class);
        assertThat(javaPojo, is(javaObject));
    }

    @Test
    public void testSerDeser_seekTimestamp() throws IOException {
        ConsumerLocalConfigsWrap javaObject = new ConsumerLocalConfigsWrap(
                new ConsumerLocalConfigs("RAW",
                        "RAW:/target/ttt",
                        true,
                        null,
                        true,
                        3,
                        50L,
                        false,
                        "$.JSON.Path",
                        null,
                        null,
                        new SeekTimestamp("2024-01-29T19:35:21.959340", "yyyy-MM-dd'T'HH:mm:ss.ssssss")));
        ObjectMapper objectMapper = new ObjectMapperProvider().get();

        String json = objectMapper.writeValueAsString(javaObject);
        assertEquals("{\n" +
                        "    \"consumerLocalConfigs\":\n" +
                        "    {\n" +
                        "        \"recordType\": \"RAW\",\n" +
                        "        \"fileDumpTo\": \"RAW:/target/ttt\",\n" +
                        "        \"commitAsync\": true,\n" +
                        "        \"showRecordsConsumed\": true,\n" +
                        "        \"maxNoOfRetryPollsOrTimeouts\": 3,\n" +
                        "        \"pollingTime\": 50,\n" +
                        "        \"cacheByTopic\": false,\n" +
                        "        \"filterByJsonPath\": \"$.JSON.Path\",\n" +
                        "        \"seekTimestamp\":\n" +
                        "        {\n" +
                        "            \"timestamp\": \"2024-01-29T19:35:21.959340\",\n" +
                        "            \"format\": \"yyyy-MM-dd'T'HH:mm:ss.ssssss\"\n" +
                        "        }\n" +
                        "    }\n" +
                        "}",
                json, LENIENT);

        ConsumerLocalConfigsWrap javaPojo = objectMapper.readValue(json, ConsumerLocalConfigsWrap.class);
        assertThat(javaPojo, is(javaObject));
    }

    @Test
    public void testSerDeser() throws IOException {
        ConsumerLocalConfigsWrap javaObject = new ConsumerLocalConfigsWrap(
                new ConsumerLocalConfigs("RAW",
                        "RAW:/target/ttt",
                        true,
                        null,
                        true,
                        3,
                        50L,
                        false,
                        "$.JSON.Path",
                        "1,0,test-topic",
                        null, null));
        ObjectMapper objectMapper = new ObjectMapperProvider().get();

        String json = objectMapper.writeValueAsString(javaObject);
        assertEquals("{\n" +
                "   \"consumerLocalConfigs\": {\n" +
                "      \"fileDumpTo\": \"RAW:/target/ttt\",\n" +
                "      \"commitAsync\": true,\n" +
                "      \"maxNoOfRetryPollsOrTimeouts\": 3,\n" +
                "      \"pollingTime\": 50,\n" +
                "      \"filterByJsonPath\": \"$.JSON.Path\",\n" +
                "      \"seek\": \"1,0,test-topic\"\n" +
                "   }\n" +
                "}",
                json, LENIENT);

        ConsumerLocalConfigsWrap javaPojo = objectMapper.readValue(json, ConsumerLocalConfigsWrap.class);
        assertThat(javaPojo, is(javaObject));
    }

    @Test
    public void testSerDeser_oneFieldOnly() throws IOException {
        ConsumerLocalConfigsWrap javaObject = new ConsumerLocalConfigsWrap(
                new ConsumerLocalConfigs("RAW", "JSON:/target/ttt",
                        null,
                        null,
                        false,
                        3,
                        null,
                        false,
                        null,
                        "1,0,test-topic",
                        null, null));

        String json = objectMapper.writeValueAsString(javaObject);
        assertEquals("{\n" +
                        "   \"consumerLocalConfigs\": {\n" +
                        "      \"fileDumpTo\": \"JSON:/target/ttt\",\n" +
                        "      \"showRecordsConsumed\": false,\n" +
                        "      \"maxNoOfRetryPollsOrTimeouts\": 3\n" +
                        "   }\n" +
                        "}",
                json, LENIENT);

        ConsumerLocalConfigsWrap javaPojo = objectMapper.readValue(json, ConsumerLocalConfigsWrap.class);
        assertThat(javaPojo, is(javaObject));
    }

    @Test
    public void testDser_json() throws IOException {
        String json = "{\n" +
                "                \"consumerLocalConfigs\": {\n" +
                "                    \"fileDumpTo\": \"target/temp/demo.txt\",\n" +
                "                    \"commitAsync\":true,\n" +
                "                    \"showRecordsConsumed\":false\n" +
                "                }\n" +
                "\n" +
                "            }";

        ConsumerLocalConfigsWrap javaPojo = objectMapper.readValue(json, ConsumerLocalConfigsWrap.class);

        assertThat(javaPojo.getConsumerLocalConfigs().getFileDumpTo(), is("target/temp/demo.txt"));
        assertThat(javaPojo.getConsumerLocalConfigs().getShowRecordsConsumed(), is(false));


    }

    @Test(expected = UnrecognizedPropertyException.class)
    public void testDser_UnRecognizedField() throws IOException {
        String json = "{\n" +
                "                \"consumerLocalConfigs\": {\n" +
                "                    \"fileDumpTo\": \"target/temp/demo.txt\",\n" +
                "                    \"commitAsync\":true,\n" +
                "                    \"showRecordsConsumed\":false,\n" +
                "                    \"MAX_NO_OF_RETRY_POLLS_OR_TIME_OUTS\": 5\n" +
                "                }\n" +
                "\n" +
                "            }";

        ConsumerLocalConfigsWrap javaPojo = objectMapper.readValue(json, ConsumerLocalConfigsWrap.class);

        assertThat(javaPojo.getConsumerLocalConfigs().getFileDumpTo(), is("target/temp/demo.txt"));
        assertThat(javaPojo.getConsumerLocalConfigs().getShowRecordsConsumed(), is(false));


    }

    // --- equals / hashCode contract tests for seek configs ---

    private ConsumerLocalConfigs baseConfigs() {
        return new ConsumerLocalConfigs(
                "RAW", "RAW:/target/ttt",
                true, null, true, 3, 50L,
                false, "$.JSON.Path",
                null, null, null);
    }

    @Test
    public void testEquals_differentSeekTimestamp_areNotEqual() {
        ConsumerLocalConfigs c1 = new ConsumerLocalConfigs(
                "RAW", "RAW:/target/ttt",
                true, null, true, 3, 50L,
                false, "$.JSON.Path",
                null, null,
                new SeekTimestamp("2024-01-29T19:35:21.959340", "yyyy-MM-dd'T'HH:mm:ss.ssssss"));
        ConsumerLocalConfigs c2 = new ConsumerLocalConfigs(
                "RAW", "RAW:/target/ttt",
                true, null, true, 3, 50L,
                false, "$.JSON.Path",
                null, null,
                new SeekTimestamp("2025-06-01T00:00:00.000000", "yyyy-MM-dd'T'HH:mm:ss.ssssss"));

        assertThat(c1, is(not(c2)));
        org.junit.Assert.assertNotEquals(c1.hashCode(), c2.hashCode());
    }

    @Test
    public void testEquals_differentSeekTimestampFormat_areNotEqual() {
        ConsumerLocalConfigs c1 = new ConsumerLocalConfigs(
                "RAW", "RAW:/target/ttt",
                true, null, true, 3, 50L,
                false, "$.JSON.Path",
                null, null,
                new SeekTimestamp("2024-01-29T19:35:21", "yyyy-MM-dd'T'HH:mm:ss"));
        ConsumerLocalConfigs c2 = new ConsumerLocalConfigs(
                "RAW", "RAW:/target/ttt",
                true, null, true, 3, 50L,
                false, "$.JSON.Path",
                null, null,
                new SeekTimestamp("2024-01-29T19:35:21", "yyyy-MM-dd'T'HH:mm:ss.ssssss"));

        assertThat(c1, is(not(c2)));
        org.junit.Assert.assertNotEquals(c1.hashCode(), c2.hashCode());
    }

    @Test
    public void testEquals_seekTimestampVsNull_areNotEqual() {
        ConsumerLocalConfigs withTimestamp = new ConsumerLocalConfigs(
                "RAW", "RAW:/target/ttt",
                true, null, true, 3, 50L,
                false, "$.JSON.Path",
                null, null,
                new SeekTimestamp("2024-01-29T19:35:21", "yyyy-MM-dd'T'HH:mm:ss"));
        ConsumerLocalConfigs withoutTimestamp = baseConfigs();

        assertThat(withTimestamp, is(not(withoutTimestamp)));
    }

    @Test
    public void testEquals_differentSeekEpoch_areNotEqual() {
        ConsumerLocalConfigs c1 = new ConsumerLocalConfigs(
                "RAW", "RAW:/target/ttt",
                true, null, true, 3, 50L,
                false, "$.JSON.Path",
                null, "1706940293669", null);
        ConsumerLocalConfigs c2 = new ConsumerLocalConfigs(
                "RAW", "RAW:/target/ttt",
                true, null, true, 3, 50L,
                false, "$.JSON.Path",
                null, "9999999999999", null);

        assertThat(c1, is(not(c2)));
        org.junit.Assert.assertNotEquals(c1.hashCode(), c2.hashCode());
    }

    @Test
    public void testEquals_sameSeekTimestamp_areEqual() {
        ConsumerLocalConfigs c1 = new ConsumerLocalConfigs(
                "RAW", "RAW:/target/ttt",
                true, null, true, 3, 50L,
                false, "$.JSON.Path",
                null, null,
                new SeekTimestamp("2024-01-29T19:35:21", "yyyy-MM-dd'T'HH:mm:ss"));
        ConsumerLocalConfigs c2 = new ConsumerLocalConfigs(
                "RAW", "RAW:/target/ttt",
                true, null, true, 3, 50L,
                false, "$.JSON.Path",
                null, null,
                new SeekTimestamp("2024-01-29T19:35:21", "yyyy-MM-dd'T'HH:mm:ss"));

        assertThat(c1, is(c2));
        org.junit.Assert.assertEquals(c1.hashCode(), c2.hashCode());
    }

    @Test
    public void testEquals_differentProtoClassType_areNotEqual() {
        ConsumerLocalConfigs c1 = new ConsumerLocalConfigs(
                "RAW", "com.example.MsgA",
                "RAW:/target/ttt",
                true, null, true, 3, 50L,
                false, "$.JSON.Path",
                null, null, null);
        ConsumerLocalConfigs c2 = new ConsumerLocalConfigs(
                "RAW", "com.example.MsgB",
                "RAW:/target/ttt",
                true, null, true, 3, 50L,
                false, "$.JSON.Path",
                null, null, null);

        assertThat(c1, is(not(c2)));
        org.junit.Assert.assertNotEquals(c1.hashCode(), c2.hashCode());
    }

    @Test
    public void testSeekTimestamp_equalsAndHashCode_valueSemantics() {
        SeekTimestamp a = new SeekTimestamp("2024-01-29T19:35:21", "yyyy-MM-dd'T'HH:mm:ss");
        SeekTimestamp b = new SeekTimestamp("2024-01-29T19:35:21", "yyyy-MM-dd'T'HH:mm:ss");
        SeekTimestamp c = new SeekTimestamp("2025-12-31T23:59:59", "yyyy-MM-dd'T'HH:mm:ss");

        // Same values → equal, same hashCode
        org.junit.Assert.assertEquals(a, b);
        org.junit.Assert.assertEquals(a.hashCode(), b.hashCode());

        // Different values → not equal
        org.junit.Assert.assertNotEquals(a, c);
    }
}