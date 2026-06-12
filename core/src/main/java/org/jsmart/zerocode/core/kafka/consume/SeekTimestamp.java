package org.jsmart.zerocode.core.kafka.consume;


import com.fasterxml.jackson.annotation.JsonCreator;
import com.fasterxml.jackson.annotation.JsonInclude;
import com.fasterxml.jackson.annotation.JsonProperty;

import java.util.Objects;

@JsonInclude(JsonInclude.Include.NON_EMPTY)
public class SeekTimestamp {

    private final String timestamp;
    private final String format;


    @JsonCreator
    public SeekTimestamp(
            @JsonProperty("timestamp") String timestamp,
            @JsonProperty("format") String format) {
        this.timestamp = timestamp;
        this.format = format;
    }

    public String getTimestamp() {
        return timestamp;
    }

    public String getFormat() {
        return format;
    }

    @Override
    public boolean equals(Object o) {
        if (this == o) return true;
        if (o == null || getClass() != o.getClass()) return false;
        SeekTimestamp that = (SeekTimestamp) o;
        return Objects.equals(timestamp, that.timestamp) &&
                Objects.equals(format, that.format);
    }

    @Override
    public int hashCode() {
        return Objects.hash(timestamp, format);
    }

    @Override
    public String toString() {
        return "SeekTimestamp{" +
                "timestamp='" + timestamp + '\'' +
                ", format='" + format + '\'' +
                '}';
    }
}
