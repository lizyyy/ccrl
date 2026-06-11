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

import org.apache.flink.api.common.functions.RuntimeContext;
import org.apache.flink.api.common.serialization.DeserializationSchema;
import org.apache.flink.api.common.typeinfo.TypeInformation;
import org.apache.flink.api.java.typeutils.RowTypeInfo;
import org.apache.flink.metrics.Counter;
import org.apache.flink.metrics.MetricGroup;
import org.apache.flink.streaming.api.functions.source.SourceFunction;
import org.apache.flink.types.Row;
import org.junit.Before;
import org.junit.Rule;
import org.junit.Test;
import org.junit.rules.TemporaryFolder;

import java.io.File;
import java.io.FileWriter;
import java.io.IOException;
import java.lang.reflect.Field;
import java.net.URI;

import static org.junit.Assert.assertTrue;
import static org.junit.Assert.fail;
import static org.mockito.ArgumentMatchers.any;
import static org.mockito.ArgumentMatchers.anyString;
import static org.mockito.Mockito.mock;
import static org.mockito.Mockito.when;

/**
 * Tests for {@link FileSource}.
 */
public class FileSourceTest {

    @Rule
    public TemporaryFolder tmpDir = new TemporaryFolder();

    private DeserializationSchema<Row> schema;
    private SourceFunction.SourceContext<Row> ctx;
    private RuntimeContext runtimeContext;
    private MetricGroup metricGroup;
    private Counter errorCounter;
    private Counter numInRecordCounter;
    private Counter numInResolveRecordCounter;

    @SuppressWarnings("unchecked")
    @Before
    public void setUp() throws Exception {
        schema = mock(DeserializationSchema.class);
        ctx = mock(SourceFunction.SourceContext.class);

        errorCounter = mock(Counter.class);
        when(errorCounter.getCount()).thenReturn(0L);

        numInRecordCounter = mock(Counter.class);
        numInResolveRecordCounter = mock(Counter.class);

        metricGroup = mock(MetricGroup.class);
        when(metricGroup.counter(anyString())).thenReturn(errorCounter)
            .thenReturn(numInRecordCounter)
            .thenReturn(numInResolveRecordCounter);

        runtimeContext = mock(RuntimeContext.class);
        when(runtimeContext.getMetricGroup()).thenReturn(metricGroup);
    }

    private FileSource createFileSource(File csvFile, boolean ignoreParseErrors) throws Exception {
        FileSource fileSource = new FileSource();

        // Use reflection to set private fields since FileSource.initSource requires a full
        // FileSourceTableInfo which is complex to construct for testing.
        setField(fileSource, "deserializationSchema", schema);
        setField(fileSource, "fileUri", csvFile.toURI());
        setField(fileSource, "charset", "UTF-8");
        setField(fileSource, "fromLine", 1);
        setField(fileSource, "ignoreParseErrors", ignoreParseErrors);
        setField(fileSource, "running", new java.util.concurrent.atomic.AtomicBoolean(true));

        // Mock the RuntimeContext by overriding getRuntimeContext
        FileSource spy = new FileSource() {
            @Override
            public RuntimeContext getRuntimeContext() {
                return runtimeContext;
            }
        };
        setField(spy, "deserializationSchema", schema);
        setField(spy, "fileUri", csvFile.toURI());
        setField(spy, "charset", "UTF-8");
        setField(spy, "fromLine", 1);
        setField(spy, "ignoreParseErrors", ignoreParseErrors);
        setField(spy, "running", new java.util.concurrent.atomic.AtomicBoolean(true));

        return spy;
    }

    private static void setField(Object target, String fieldName, Object value) throws Exception {
        Field field = findField(target.getClass(), fieldName);
        field.setAccessible(true);
        field.set(target, value);
    }

    private static Field findField(Class<?> clazz, String fieldName) throws NoSuchFieldException {
        Class<?> current = clazz;
        while (current != null) {
            try {
                return current.getDeclaredField(fieldName);
            } catch (NoSuchFieldException e) {
                current = current.getSuperclass();
            }
        }
        throw new NoSuchFieldException(fieldName);
    }

    private File createCsvFile(String content) throws IOException {
        File file = tmpDir.newFile("test.csv");
        try (FileWriter writer = new FileWriter(file)) {
            writer.write(content);
        }
        return file;
    }

    @Test
    public void testIgnoreParseErrorsTrue_skipsBadRows() throws Exception {
        File csvFile = createCsvFile("good1\ngood2\nbad3\n");

        when(schema.deserialize(any(byte[].class)))
            .thenReturn(Row.of("good1"))
            .thenReturn(Row.of("good2"))
            .thenThrow(new IOException("parse error"));

        FileSource fileSource = createFileSource(csvFile, true);
        fileSource.run(ctx);

        // Should not throw; bad rows are skipped silently
        org.mockito.Mockito.verify(ctx, org.mockito.Mockito.times(2)).collect(any(Row.class));
        org.mockito.Mockito.verify(errorCounter, org.mockito.Mockito.times(1)).inc();
    }

    @Test
    public void testIgnoreParseErrorsFalse_failsOnBadRow() throws Exception {
        File csvFile = createCsvFile("good1\nbad2\n");

        when(schema.deserialize(any(byte[].class)))
            .thenReturn(Row.of("good1"))
            .thenThrow(new IOException("parse error"));

        FileSource fileSource = createFileSource(csvFile, false);

        try {
            fileSource.run(ctx);
            fail("Expected IOException to be thrown when ignoreParseErrors=false");
        } catch (IOException e) {
            assertTrue(e.getMessage().contains("Failed to deserialize line"));
        }
    }

    @Test
    public void testDefaultIgnoreParseErrors() throws Exception {
        File csvFile = createCsvFile("row1\n");
        when(schema.deserialize(any(byte[].class))).thenReturn(Row.of("row1"));

        FileSource fileSource = new FileSource();
        // Verify the default value of ignoreParseErrors is true
        Field field = findField(FileSource.class, "ignoreParseErrors");
        field.setAccessible(true);
        boolean defaultValue = (boolean) field.get(fileSource);
        assertTrue("Default ignoreParseErrors should be true", defaultValue);
    }
}
