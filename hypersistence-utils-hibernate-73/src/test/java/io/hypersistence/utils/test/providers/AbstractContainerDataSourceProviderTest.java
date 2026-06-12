package io.hypersistence.utils.test.providers;

import org.hibernate.dialect.Database;
import org.junit.Test;
import org.mockito.Mockito;
import org.testcontainers.containers.JdbcDatabaseContainer;

import javax.sql.DataSource;
import java.sql.SQLException;
import java.util.ArrayList;
import java.util.List;
import java.util.concurrent.*;
import java.util.concurrent.atomic.AtomicInteger;

import static org.junit.Assert.*;

public class AbstractContainerDataSourceProviderTest {

    @Test
    public void testConcurrentFallbackStartsSingleContainer() throws Exception {
        int threadCount = 8;
        AtomicInteger initCount = new AtomicInteger(0);
        CountDownLatch startLatch = new CountDownLatch(1);

        JdbcDatabaseContainer mockContainer = createMockContainer();

        DataSource failingDs = Mockito.mock(DataSource.class);
        Mockito.when(failingDs.getConnection())
            .thenThrow(new SQLException("No local DB"));

        AbstractContainerDataSourceProvider provider =
            new AbstractContainerDataSourceProvider() {

                @Override
                public void initContainer(String username, String password) {
                    initCount.incrementAndGet();
                    try {
                        Thread.sleep(50);
                    } catch (InterruptedException e) {
                        Thread.currentThread().interrupt();
                    }
                    super.initContainer(username, password);
                }

                @Override
                public JdbcDatabaseContainer newJdbcDatabaseContainer() {
                    return mockContainer;
                }

                @Override
                protected String defaultJdbcUrl() {
                    return "jdbc:fake://localhost/test";
                }

                @Override
                protected DataSource newDataSource() {
                    return failingDs;
                }

                @Override
                public Database database() {
                    return Database.POSTGRESQL;
                }

                @Override
                public String hibernateDialect() {
                    return "org.hibernate.dialect.PostgreSQLDialect";
                }

                @Override
                public String username() {
                    return "test";
                }

                @Override
                public String password() {
                    return "test";
                }
            };

        ExecutorService executor = Executors.newFixedThreadPool(threadCount);
        List<Future<DataSource>> futures = new ArrayList<>();

        for (int i = 0; i < threadCount; i++) {
            futures.add(executor.submit(() -> {
                startLatch.await();
                return provider.dataSource();
            }));
        }

        startLatch.countDown();

        for (Future<DataSource> future : futures) {
            assertNotNull(future.get(5, TimeUnit.SECONDS));
        }

        executor.shutdown();
        assertTrue(executor.awaitTermination(10, TimeUnit.SECONDS));

        assertEquals(
            "Container should be initialized exactly once",
            1,
            initCount.get()
        );

        Mockito.verify(mockContainer, Mockito.times(1)).start();
    }

    private static JdbcDatabaseContainer createMockContainer() {
        JdbcDatabaseContainer mock = Mockito.mock(JdbcDatabaseContainer.class);
        Mockito.doReturn(mock).when(mock).withReuse(Mockito.anyBoolean());
        Mockito.doReturn(mock).when(mock).withEnv(Mockito.anyMap());
        Mockito.doReturn(mock).when(mock).withTmpFs(Mockito.anyMap());
        Mockito.doReturn(mock).when(mock).withDatabaseName(Mockito.anyString());
        Mockito.doReturn(mock).when(mock).withUsername(Mockito.anyString());
        Mockito.doReturn(mock).when(mock).withPassword(Mockito.anyString());
        return mock;
    }
}
