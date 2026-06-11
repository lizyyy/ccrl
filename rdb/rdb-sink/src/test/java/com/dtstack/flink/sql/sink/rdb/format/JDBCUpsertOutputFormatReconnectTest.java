package com.dtstack.flink.sql.sink.rdb.format;

import com.dtstack.flink.sql.core.rdb.util.JdbcConnectionUtil;
import com.dtstack.flink.sql.sink.rdb.JDBCOptions;
import com.dtstack.flink.sql.sink.rdb.dialect.ConcreteJDBCDialect;
import com.dtstack.flink.sql.sink.rdb.dialect.JDBCDialect;
import com.dtstack.flink.sql.sink.rdb.writer.JDBCWriter;
import org.apache.flink.metrics.SimpleCounter;
import org.junit.Before;
import org.junit.Test;
import org.junit.runner.RunWith;
import org.powermock.api.mockito.PowerMockito;
import org.powermock.core.classloader.annotations.PrepareForTest;
import org.powermock.modules.junit4.PowerMockRunner;
import org.powermock.reflect.Whitebox;

import java.sql.Connection;
import java.sql.SQLException;

import static org.junit.Assert.assertEquals;
import static org.junit.Assert.fail;
import static org.mockito.Mockito.mock;
import static org.mockito.Mockito.never;
import static org.mockito.Mockito.verify;
import static org.mockito.Mockito.when;

/**
 * Unit tests for reconnect observability in {@link JDBCUpsertOutputFormat#checkConnectionOpen()}.
 * These tests do NOT require a real database connection.
 */
@RunWith(PowerMockRunner.class)
@PrepareForTest({
    JdbcConnectionUtil.class
})
public class JDBCUpsertOutputFormatReconnectTest {

    private JDBCUpsertOutputFormat outputFormat;
    private Connection mockConnection;
    private Connection newMockConnection;
    private JDBCWriter mockWriter;
    private SimpleCounter reconnectCounter;

    @Before
    public void setUp() throws Exception {
        JDBCOptions options = JDBCOptions.builder()
            .setDriverName("org.postgresql.Driver")
            .setDbUrl("jdbc:postgresql://localhost:5432/testdb")
            .setUsername("test_user")
            .setPassword("test_pass")
            .setTableName("test_table")
            .setDialect(new ConcreteJDBCDialect())
            .setSchema("test_schema")
            .build();

        outputFormat = JDBCUpsertOutputFormat.builder()
            .setOptions(options)
            .setFieldNames(new String[]{"id", "name"})
            .build();

        mockConnection = mock(Connection.class);
        newMockConnection = mock(Connection.class);
        mockWriter = mock(JDBCWriter.class);
        reconnectCounter = new SimpleCounter();

        Whitebox.setInternalState(outputFormat, "connection", mockConnection);
        Whitebox.setInternalState(outputFormat, "jdbcWriter", mockWriter);
        Whitebox.setInternalState(outputFormat, "reconnectAttempts", (Object) reconnectCounter);

        PowerMockito.mockStatic(JdbcConnectionUtil.class);
    }

    @Test
    public void testValidConnection_noReconnect() throws Exception {
        when(mockConnection.isValid(10)).thenReturn(true);

        Whitebox.invokeMethod(outputFormat, "checkConnectionOpen");

        assertEquals(0L, reconnectCounter.getCount());
        verify(mockWriter, never()).prepareStatement(org.mockito.ArgumentMatchers.any());
    }

    @Test
    public void testInvalidConnection_reconnectSuccess() throws Exception {
        when(mockConnection.isValid(10)).thenReturn(false);
        PowerMockito.when(JdbcConnectionUtil.getConnectionWithRetry(
            org.mockito.ArgumentMatchers.anyString(),
            org.mockito.ArgumentMatchers.anyString(),
            org.mockito.ArgumentMatchers.anyString(),
            org.mockito.ArgumentMatchers.anyString()
        )).thenReturn(newMockConnection);

        Whitebox.invokeMethod(outputFormat, "checkConnectionOpen");

        assertEquals(1L, reconnectCounter.getCount());
        verify(mockWriter).prepareStatement(newMockConnection);
        // Verify the connection field was updated
        Connection actualConnection = Whitebox.getInternalState(outputFormat, "connection");
        assertEquals(newMockConnection, actualConnection);
    }

    @Test
    public void testInvalidConnection_reconnectFailsWithRuntimeException() throws Exception {
        when(mockConnection.isValid(10)).thenReturn(false);
        RuntimeException reconnectFailure = new RuntimeException("Connection refused");
        PowerMockito.when(JdbcConnectionUtil.getConnectionWithRetry(
            org.mockito.ArgumentMatchers.anyString(),
            org.mockito.ArgumentMatchers.anyString(),
            org.mockito.ArgumentMatchers.anyString(),
            org.mockito.ArgumentMatchers.anyString()
        )).thenThrow(reconnectFailure);

        try {
            Whitebox.invokeMethod(outputFormat, "checkConnectionOpen");
            fail("Expected RuntimeException to propagate");
        } catch (RuntimeException e) {
            assertEquals("Connection refused", e.getMessage());
        }

        assertEquals(1L, reconnectCounter.getCount());
        verify(mockWriter, never()).prepareStatement(org.mockito.ArgumentMatchers.any());
    }

    @Test
    public void testInvalidConnection_prepareStatementFails() throws Exception {
        when(mockConnection.isValid(10)).thenReturn(false);
        PowerMockito.when(JdbcConnectionUtil.getConnectionWithRetry(
            org.mockito.ArgumentMatchers.anyString(),
            org.mockito.ArgumentMatchers.anyString(),
            org.mockito.ArgumentMatchers.anyString(),
            org.mockito.ArgumentMatchers.anyString()
        )).thenReturn(newMockConnection);

        SQLException prepareFailure = new SQLException("prepareStatement failed");
        org.mockito.Mockito.doThrow(prepareFailure)
            .when(mockWriter).prepareStatement(newMockConnection);

        // SQLException from prepareStatement is swallowed (preserving original behavior)
        Whitebox.invokeMethod(outputFormat, "checkConnectionOpen");

        assertEquals(1L, reconnectCounter.getCount());
    }

    @Test
    public void testIsValidThrows_reconnectAttempted() throws Exception {
        when(mockConnection.isValid(10)).thenThrow(new SQLException("Connection reset"));
        PowerMockito.when(JdbcConnectionUtil.getConnectionWithRetry(
            org.mockito.ArgumentMatchers.anyString(),
            org.mockito.ArgumentMatchers.anyString(),
            org.mockito.ArgumentMatchers.anyString(),
            org.mockito.ArgumentMatchers.anyString()
        )).thenReturn(newMockConnection);

        Whitebox.invokeMethod(outputFormat, "checkConnectionOpen");

        assertEquals(1L, reconnectCounter.getCount());
        verify(mockWriter).prepareStatement(newMockConnection);
        Connection actualConnection = Whitebox.getInternalState(outputFormat, "connection");
        assertEquals(newMockConnection, actualConnection);
    }

    @Test
    public void testMultipleReconnects_counterAccumulates() throws Exception {
        // First reconnect
        when(mockConnection.isValid(10)).thenReturn(false);
        PowerMockito.when(JdbcConnectionUtil.getConnectionWithRetry(
            org.mockito.ArgumentMatchers.anyString(),
            org.mockito.ArgumentMatchers.anyString(),
            org.mockito.ArgumentMatchers.anyString(),
            org.mockito.ArgumentMatchers.anyString()
        )).thenReturn(newMockConnection);

        Whitebox.invokeMethod(outputFormat, "checkConnectionOpen");

        // Second reconnect — now the new connection is also invalid
        Connection thirdConnection = mock(Connection.class);
        when(newMockConnection.isValid(10)).thenReturn(false);
        PowerMockito.when(JdbcConnectionUtil.getConnectionWithRetry(
            org.mockito.ArgumentMatchers.anyString(),
            org.mockito.ArgumentMatchers.anyString(),
            org.mockito.ArgumentMatchers.anyString(),
            org.mockito.ArgumentMatchers.anyString()
        )).thenReturn(thirdConnection);

        Whitebox.invokeMethod(outputFormat, "checkConnectionOpen");

        assertEquals(2L, reconnectCounter.getCount());
    }
}
