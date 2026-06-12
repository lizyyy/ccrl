package org.jsmart.zerocode.core.kafka.helper;

import org.apache.kafka.clients.producer.ProducerRecord;
import org.apache.kafka.common.header.Header;
import org.hamcrest.CoreMatchers;
import org.junit.Test;

import java.nio.charset.StandardCharsets;
import java.util.Collections;
import java.util.HashMap;
import java.util.Map;

import static org.junit.Assert.*;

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
    public void should_build_producer_record_with_chinese_header_value() {
        ProducerRecord<Object, Object> producerRecord = ProducerRecordBuilder
                .from("topic", "key", "value")
                .withHeaders(Collections.singletonMap("headerKey", "你好世界"))
                .build();

        assertMandatoryProperties(producerRecord);
        Header[] headers = producerRecord.headers().toArray();
        assertEquals(1, headers.length);
        assertEquals("headerKey", headers[0].key());
        assertThat("你好世界".getBytes(StandardCharsets.UTF_8), CoreMatchers.equalTo(headers[0].value()));
    }

    @Test
    public void should_build_producer_record_with_null_header_value() {
        Map<String, String> headerMap = new HashMap<>();
        headerMap.put("tombstoneKey", null);

        ProducerRecord<Object, Object> producerRecord = ProducerRecordBuilder
                .from("topic", "key", "value")
                .withHeaders(headerMap)
                .build();

        assertMandatoryProperties(producerRecord);
        Header[] headers = producerRecord.headers().toArray();
        assertEquals(1, headers.length);
        assertEquals("tombstoneKey", headers[0].key());
        assertNull(headers[0].value());
    }

    private void assertMandatoryProperties(ProducerRecord<Object, Object> producerRecord) {
        assertEquals("topic", producerRecord.topic());
        assertEquals("key", producerRecord.key());
        assertEquals("value", producerRecord.value());
    }
}
