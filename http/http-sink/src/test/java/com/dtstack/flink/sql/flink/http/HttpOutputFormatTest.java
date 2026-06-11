/*
 * Licensed to the Apache Software Foundation (ASF) under one
 * or more contributor license agreements.  See the NOTICE file
 * distributed with this work for additional information
 * regarding copyright ownership.  The ASF licenses this file
 * to you under the Apache License, Version 2.0 (the
 * "License"); you may not use this file except in compliance
 * with the License.  You may obtain a copy of the License at
 *
 *     http://www.apache.org/licenses/LICENSE-2.0
 *
 * Unless required by applicable law or agreed to in writing, software
 * distributed under the License is distributed on an "AS IS" BASIS,
 * WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
 * See the License for the specific language governing permissions and
 * limitations under the License.
 */

package com.dtstack.flink.sql.flink.http;

import com.dtstack.flink.sql.sink.http.DtHttpClient;
import com.dtstack.flink.sql.sink.http.HttpOutputFormat;
import com.dtstack.flink.sql.sink.http.table.HttpTableInfo;
import org.apache.flink.api.java.tuple.Tuple2;
import org.apache.flink.metrics.Counter;
import org.apache.flink.types.Row;
import org.junit.Before;
import org.junit.Test;
import org.junit.runner.RunWith;
import org.mockito.InjectMocks;
import org.mockito.MockitoAnnotations;
import org.powermock.api.mockito.PowerMockito;
import org.powermock.core.classloader.annotations.PrepareForTest;
import org.powermock.modules.junit4.PowerMockRunner;
import org.powermock.reflect.Whitebox;

import java.io.IOException;

import static org.junit.Assert.assertEquals;
import static org.mockito.ArgumentMatchers.anyString;
import static org.mockito.Mockito.mock;
import static org.mockito.Mockito.when;

@RunWith(PowerMockRunner.class)
@PrepareForTest({DtHttpClient.class})
public class HttpOutputFormatTest {

    @InjectMocks
    private HttpOutputFormat httpOutputFormat;

    private HttpTableInfo httpTableInfo;
    private Counter outRecords;
    private Counter outDirtyRecords;

    @Before
    public void setUp() throws Exception {
        MockitoAnnotations.initMocks(this);

        httpTableInfo = new HttpTableInfo();
        httpTableInfo.setName("testTable");
        httpTableInfo.setUrl("http://localhost:8080/test");
        httpTableInfo.setDelay(0);
        httpTableInfo.setFlag("");
        httpTableInfo.setMaxNumRetries(3);
        httpTableInfo.setFields(new String[]{"id", "name"});
        httpTableInfo.setFieldClasses(new Class[]{Integer.class, String.class});

        outRecords = mock(Counter.class);
        outDirtyRecords = mock(Counter.class);
        when(outRecords.getCount()).thenReturn(0L);
        when(outDirtyRecords.getCount()).thenReturn(0L);

        Whitebox.setInternalState(httpOutputFormat, "httpTableInfo", httpTableInfo);
        Whitebox.setInternalState(httpOutputFormat, "outRecords", outRecords);
        Whitebox.setInternalState(httpOutputFormat, "outDirtyRecords", outDirtyRecords);

        PowerMockito.mockStatic(DtHttpClient.class);
    }

    private Tuple2<Boolean, Row> buildRecord(Object id, Object name) {
        Row row = new Row(2);
        row.setField(0, id);
        row.setField(1, name);
        return new Tuple2<>(true, row);
    }

    @Test
    public void testWriteRecordSuccess() throws Exception {
        PowerMockito.doNothing().when(DtHttpClient.class, "post", anyString(), anyString());

        httpOutputFormat.writeRecord(buildRecord(1, "alice"));

        PowerMockito.verifyStatic(DtHttpClient.class);
        DtHttpClient.post(anyString(), anyString());
        org.mockito.Mockito.verify(outRecords).inc();
        org.mockito.Mockito.verify(outDirtyRecords, org.mockito.Mockito.never()).inc();
    }

    @Test
    public void testWriteRecordRetractSkipped() throws Exception {
        Row row = new Row(2);
        row.setField(0, 1);
        row.setField(1, "alice");
        Tuple2<Boolean, Row> record = new Tuple2<>(false, row);

        httpOutputFormat.writeRecord(record);

        PowerMockito.verifyStatic(DtHttpClient.class, org.mockito.Mockito.never());
        DtHttpClient.post(anyString(), anyString());
        org.mockito.Mockito.verify(outRecords, org.mockito.Mockito.never()).inc();
    }

    @Test
    public void testWriteRecordRetryThenSuccess() throws Exception {
        PowerMockito.doThrow(new IOException("HTTP POST failed with status code: 500"))
                .doThrow(new IOException("HTTP POST failed with status code: 500"))
                .doNothing()
                .when(DtHttpClient.class, "post", anyString(), anyString());

        httpOutputFormat.writeRecord(buildRecord(1, "alice"));

        PowerMockito.verifyStatic(DtHttpClient.class, org.mockito.Mockito.times(3));
        DtHttpClient.post(anyString(), anyString());
        org.mockito.Mockito.verify(outRecords).inc();
        org.mockito.Mockito.verify(outDirtyRecords, org.mockito.Mockito.never()).inc();
    }

    @Test
    public void testWriteRecordRetryExhausted() throws Exception {
        httpTableInfo.setMaxNumRetries(2);

        PowerMockito.doThrow(new IOException("HTTP POST failed with status code: 500"))
                .when(DtHttpClient.class, "post", anyString(), anyString());

        httpOutputFormat.writeRecord(buildRecord(1, "alice"));

        // 1 initial + 2 retries = 3 total attempts
        PowerMockito.verifyStatic(DtHttpClient.class, org.mockito.Mockito.times(3));
        DtHttpClient.post(anyString(), anyString());
        org.mockito.Mockito.verify(outRecords, org.mockito.Mockito.never()).inc();
        org.mockito.Mockito.verify(outDirtyRecords).inc();
    }

    @Test
    public void testWriteRecordNoRetry() throws Exception {
        httpTableInfo.setMaxNumRetries(0);

        PowerMockito.doThrow(new IOException("HTTP POST failed with status code: 500"))
                .when(DtHttpClient.class, "post", anyString(), anyString());

        httpOutputFormat.writeRecord(buildRecord(1, "alice"));

        // only 1 attempt, no retry
        PowerMockito.verifyStatic(DtHttpClient.class, org.mockito.Mockito.times(1));
        DtHttpClient.post(anyString(), anyString());
        org.mockito.Mockito.verify(outRecords, org.mockito.Mockito.never()).inc();
        org.mockito.Mockito.verify(outDirtyRecords).inc();
    }

    @Test
    public void testWriteRecordWithFlag() throws Exception {
        httpTableInfo.setFlag("test-flag");

        PowerMockito.doNothing().when(DtHttpClient.class, "post", anyString(), anyString());

        httpOutputFormat.writeRecord(buildRecord(1, "alice"));

        org.mockito.Mockito.verify(outRecords).inc();
    }
}
