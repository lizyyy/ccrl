package io.hypersistence.utils.test.providers;

import org.testcontainers.containers.JdbcDatabaseContainer;

import javax.sql.DataSource;
import java.sql.Connection;
import java.sql.SQLException;
import java.util.Collections;

/**
 * @author Vlad Mihalcea
 */
public abstract class AbstractContainerDataSourceProvider implements DataSourceProvider {

    private volatile JdbcDatabaseContainer container;

    private final Object containerLock = new Object();

    public JdbcDatabaseContainer getContainer() {
        return container;
    }

    public void initContainer(String username, String password) {
        JdbcDatabaseContainer newContainer = (JdbcDatabaseContainer) newJdbcDatabaseContainer()
            .withReuse(true)
            .withEnv(Collections.singletonMap("ACCEPT_EULA", "Y"))
            .withTmpFs(Collections.singletonMap("/testtmpfs", "rw"));
        if (supportsDatabaseName()) {
            newContainer.withDatabaseName("high-performance-java-persistence");
        }
        if (supportsCredentials()) {
            newContainer.withUsername(username).withPassword(password);
        }
        newContainer.start();
        container = newContainer;
    }

    @Override
    public DataSource dataSource() {
        DataSource dataSource = newDataSource();
        try (Connection connection = dataSource.getConnection()) {
            return dataSource;
        } catch (SQLException e) {
            if (container == null) {
                synchronized (containerLock) {
                    if (container == null) {
                        initContainer(username(), password());
                    }
                }
            }
            return newDataSource();
        }
    }

    @Override
    public String url() {
        return container != null ?
            container.getJdbcUrl() :
            defaultJdbcUrl();
    }

    protected abstract String defaultJdbcUrl();

    protected abstract DataSource newDataSource();
}
