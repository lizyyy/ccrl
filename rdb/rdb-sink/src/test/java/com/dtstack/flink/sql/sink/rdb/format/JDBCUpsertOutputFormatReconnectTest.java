package com.dtstack.flink.sql.sink.rdb.format;

import com.dtstack.flink.sql.core.rdb.util.JdbcConnectionUtil;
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
import static org.mockito.ArgumentMatchers.anyInt;
import static org.mockito.ArgumentMatchers.anyString;
import static org.mockito.Mockito.never;
import static org.mockito.Mockito.verify;
import static org.powermock.api.mockito.PowerMockito.mock;

@RunWith(PowerMockRunner.class)
@PrepareForTest({JdbcConnectionUtil.class})
public class JDBCUpsertOutputFormatReconnectTest {

    private JDBCUpsertOutputFormat outputFormat;
    private Connection oldConnection;
    private Connection newConnection;
    private JDBCWriter jdbcWriter;
    private SimpleCounter reconnectSuccessCounter;
    private SimpleCounter reconnectFailedCounter;

    @Before
    public void setUp() throws Exception {
        outputFormat = Whitebox.newInstance(JDBCUpsertOutputFormat.class);

        oldConnection = mock(Connection.class);
        newConnection = mock(Connection.class);
        jdbcWriter = mock(JDBCWriter.class);

        reconnectSuccessCounter = new SimpleCounter();
        reconnectFailedCounter = new SimpleCounter();

        Whitebox.setInternalState(outputFormat, "connection", oldConnection);
        Whitebox.setInternalState(outputFormat, "jdbcWriter", jdbcWriter);
        Whitebox.setInternalState(outputFormat, "reconnectSuccessCounter", reconnectSuccessCounter);
        Whitebox.setInternalState(outputFormat, "reconnectFailedCounter", reconnectFailedCounter);
        Whitebox.setInternalState(outputFormat, "driverName", "org.postgresql.Driver");
        Whitebox.setInternalState(outputFormat, "dbURL", "jdbc:postgresql://localhost/test");
        Whitebox.setInternalState(outputFormat, "username", "user");
        Whitebox.setInternalState(outputFormat, "password", "pass");

        PowerMockito.mockStatic(JdbcConnectionUtil.class);
    }

    @Test
    public void testReconnectSuccess() throws Exception {
        PowerMockito.when(oldConnection.isValid(anyInt())).thenReturn(false);
        PowerMockito.when(
            JdbcConnectionUtil.getConnectionWithRetry(anyString(), anyString(), anyString(), anyString())
        ).thenReturn(newConnection);

        Whitebox.invokeMethod(outputFormat, "checkConnectionOpen");

        assertEquals(1, reconnectSuccessCounter.getCount());
        assertEquals(0, reconnectFailedCounter.getCount());
        verify(jdbcWriter).prepareStatement(newConnection);
    }

    @Test
    public void testReconnectFailedOnPrepareStatement() throws Exception {
        PowerMockito.when(oldConnection.isValid(anyInt())).thenReturn(false);
        PowerMockito.when(
            JdbcConnectionUtil.getConnectionWithRetry(anyString(), anyString(), anyString(), anyString())
        ).thenReturn(newConnection);
        PowerMockito.doThrow(new SQLException("prepare failed"))
            .when(jdbcWriter).prepareStatement(newConnection);

        Whitebox.invokeMethod(outputFormat, "checkConnectionOpen");

        assertEquals(0, reconnectSuccessCounter.getCount());
        assertEquals(1, reconnectFailedCounter.getCount());
    }

    @Test
    public void testConnectionValidNoReconnect() throws Exception {
        PowerMockito.when(oldConnection.isValid(anyInt())).thenReturn(true);

        Whitebox.invokeMethod(outputFormat, "checkConnectionOpen");

        assertEquals(0, reconnectSuccessCounter.getCount());
        assertEquals(0, reconnectFailedCounter.getCount());
        PowerMockito.verifyStatic(JdbcConnectionUtil.class, never());
        JdbcConnectionUtil.getConnectionWithRetry(anyString(), anyString(), anyString(), anyString());
    }

    @Test
    public void testIsValidThrowsSQLException() throws Exception {
        PowerMockito.when(oldConnection.isValid(anyInt())).thenThrow(new SQLException("connection dead"));

        Whitebox.invokeMethod(outputFormat, "checkConnectionOpen");

        assertEquals(0, reconnectSuccessCounter.getCount());
        assertEquals(1, reconnectFailedCounter.getCount());
    }
}
