package org.jsmart.zerocode.core.kafka.helper;

import org.apache.kafka.clients.producer.ProducerRecord;
import org.apache.kafka.common.header.Header;
import org.hamcrest.CoreMatchers;
import org.junit.Test;

import java.nio.charset.StandardCharsets;
import java.util.Collections;
import java.util.LinkedHashMap;
import java.util.Map;

import static org.junit.Assert.assertArrayEquals;
import static org.junit.Assert.assertEquals;
import static org.junit.Assert.assertNull;
import static org.junit.Assert.assertThat;

public class ProducerRecordBuilderTest {

    @Test
    public void should_build_producer_record_without_headers() {
        ProducerRecord<Object, Object> producerRecord = ProducerRecordBuilder
                .from("topic", "key", "value")
                .build();

        assertMandatoryProperties(producerRecord);
    }

    @Test
    public void should_build_producer_record_with_headers() {
        ProducerRecord<Object, Object> producerRecord = ProducerRecordBuilder
                .from("topic", "key", "value")
                .withHeaders(Collections.singletonMap("headerKey", "headerValue"))
                .build();

        assertMandatoryProperties(producerRecord);
        Header[] headers = producerRecord.headers().toArray();
        assertEquals(1, headers.length);
        assertEquals("headerKey", headers[0].key());
        assertThat("headerValue".getBytes(StandardCharsets.UTF_8), CoreMatchers.equalTo(headers[0].value()));
    }

    @Test
    public void should_build_producer_record_with_utf8_header() {
        String chineseValue = "你好世界";
        ProducerRecord<Object, Object> producerRecord = ProducerRecordBuilder
                .from("topic", "key", "value")
                .withHeaders(Collections.singletonMap("chineseHeader", chineseValue))
                .build();

        assertMandatoryProperties(producerRecord);
        Header[] headers = producerRecord.headers().toArray();
        assertEquals(1, headers.length);
        assertEquals("chineseHeader", headers[0].key());
        assertArrayEquals(chineseValue.getBytes(StandardCharsets.UTF_8), headers[0].value());
    }

    @Test
    public void should_build_producer_record_with_null_tombstone_header() {
        Map<String, String> headerMap = new LinkedHashMap<>();
        headerMap.put("alive", "yes");
        headerMap.put("tombstone", null);

        ProducerRecord<Object, Object> producerRecord = ProducerRecordBuilder
                .from("topic", "key", "value")
                .withHeaders(headerMap)
                .build();

        assertMandatoryProperties(producerRecord);
        Header[] headers = producerRecord.headers().toArray();
        assertEquals(2, headers.length);
        assertEquals("alive", headers[0].key());
        assertArrayEquals("yes".getBytes(StandardCharsets.UTF_8), headers[0].value());
        assertEquals("tombstone", headers[1].key());
        assertNull(headers[1].value());
    }

    private void assertMandatoryProperties(ProducerRecord<Object, Object> producerRecord) {
        assertEquals("topic", producerRecord.topic());
        assertEquals("key", producerRecord.key());
        assertEquals("value", producerRecord.value());
    }
}
