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

package com.dtstack.flink.sql.source.file;

import com.dtstack.flink.sql.util.ThreadUtil;
import org.apache.flink.api.common.functions.RuntimeContext;
import org.apache.flink.api.common.serialization.DeserializationSchema;
import org.apache.flink.metrics.Counter;
import org.apache.flink.metrics.MetricGroup;
import org.apache.flink.streaming.api.functions.source.SourceFunction;
import org.apache.flink.types.Row;
import org.junit.Before;
import org.junit.Test;
import org.junit.runner.RunWith;
import org.mockito.Mock;
import org.mockito.MockitoAnnotations;
import org.powermock.api.mockito.PowerMockito;
import org.powermock.core.classloader.annotations.PrepareForTest;
import org.powermock.modules.junit4.PowerMockRunner;
import org.powermock.reflect.Whitebox;

import java.io.File;
import java.io.IOException;
import java.nio.file.Files;
import java.util.Arrays;

import static org.mockito.ArgumentMatchers.any;
import static org.mockito.ArgumentMatchers.anyString;
import static org.mockito.Mockito.doReturn;
import static org.mockito.Mockito.spy;
import static org.mockito.Mockito.times;
import static org.mockito.Mockito.verify;
import static org.mockito.Mockito.when;

/**
 * @author tiezhu
 * @date 2021/3/10
 * Company dtstack
 */
@RunWith(PowerMockRunner.class)
@PrepareForTest({ThreadUtil.class})
public class FileSourceTest {

    @Mock
    private RuntimeContext runtimeContext;

    @Mock
    private MetricGroup metricGroup;

    @Mock
    private Counter counter;

    @SuppressWarnings("unchecked")
    @Mock
    private SourceFunction.SourceContext<Row> sourceContext;

    @SuppressWarnings("unchecked")
    @Mock
    private DeserializationSchema<Row> deserializationSchema;

    private FileSource fileSource;

    @Before
    public void setUp() {
        MockitoAnnotations.initMocks(this);
        PowerMockito.mockStatic(ThreadUtil.class);

        when(runtimeContext.getMetricGroup()).thenReturn(metricGroup);
        when(metricGroup.counter(anyString())).thenReturn(counter);
        when(counter.getCount()).thenReturn(0L);

        fileSource = spy(new FileSource());
        doReturn(runtimeContext).when(fileSource).getRuntimeContext();
    }

    @Test
    public void testRunWithSkipStrategy() throws Exception {
        File testFile = File.createTempFile("fileSourceTest_skip", ".csv");
        testFile.deleteOnExit();
        Files.write(testFile.toPath(), Arrays.asList("good1", "bad", "good2"));

        Row row1 = new Row(1);
        row1.setField(0, "good1");
        Row row2 = new Row(1);
        row2.setField(0, "good2");

        when(deserializationSchema.deserialize("good1".getBytes())).thenReturn(row1);
        when(deserializationSchema.deserialize("bad".getBytes())).thenThrow(new IOException("bad row"));
        when(deserializationSchema.deserialize("good2".getBytes())).thenReturn(row2);

        Whitebox.setInternalState(fileSource, "deserializationSchema", deserializationSchema);
        Whitebox.setInternalState(fileSource, "fileUri", testFile.toURI());
        Whitebox.setInternalState(fileSource, "charset", "UTF-8");
        Whitebox.setInternalState(fileSource, "fromLine", 1);
        Whitebox.setInternalState(fileSource, "errorHandleStrategy", FileSourceConstant.ERROR_HANDLE_STRATEGY_SKIP);

        fileSource.run(sourceContext);

        verify(sourceContext, times(2)).collect(any(Row.class));
    }

    @Test(expected = RuntimeException.class)
    public void testRunWithFailStrategy() throws Exception {
        File testFile = File.createTempFile("fileSourceTest_fail", ".csv");
        testFile.deleteOnExit();
        Files.write(testFile.toPath(), Arrays.asList("good1", "bad"));

        Row row1 = new Row(1);
        row1.setField(0, "good1");

        when(deserializationSchema.deserialize("good1".getBytes())).thenReturn(row1);
        when(deserializationSchema.deserialize("bad".getBytes())).thenThrow(new IOException("bad row"));

        Whitebox.setInternalState(fileSource, "deserializationSchema", deserializationSchema);
        Whitebox.setInternalState(fileSource, "fileUri", testFile.toURI());
        Whitebox.setInternalState(fileSource, "charset", "UTF-8");
        Whitebox.setInternalState(fileSource, "fromLine", 1);
        Whitebox.setInternalState(fileSource, "errorHandleStrategy", FileSourceConstant.ERROR_HANDLE_STRATEGY_FAIL);

        fileSource.run(sourceContext);
    }

    @Test
    public void testRunWithDefaultStrategy() throws Exception {
        File testFile = File.createTempFile("fileSourceTest_default", ".csv");
        testFile.deleteOnExit();
        Files.write(testFile.toPath(), Arrays.asList("good1", "bad", "good2"));

        Row row1 = new Row(1);
        row1.setField(0, "good1");
        Row row2 = new Row(1);
        row2.setField(0, "good2");

        when(deserializationSchema.deserialize("good1".getBytes())).thenReturn(row1);
        when(deserializationSchema.deserialize("bad".getBytes())).thenThrow(new IOException("bad row"));
        when(deserializationSchema.deserialize("good2".getBytes())).thenReturn(row2);

        Whitebox.setInternalState(fileSource, "deserializationSchema", deserializationSchema);
        Whitebox.setInternalState(fileSource, "fileUri", testFile.toURI());
        Whitebox.setInternalState(fileSource, "charset", "UTF-8");
        Whitebox.setInternalState(fileSource, "fromLine", 1);
        Whitebox.setInternalState(fileSource, "errorHandleStrategy", FileSourceConstant.DEFAULT_ERROR_HANDLE_STRATEGY);

        fileSource.run(sourceContext);

        // default strategy is skip, so bad rows are skipped and good rows are collected
        verify(sourceContext, times(2)).collect(any(Row.class));
    }
}
