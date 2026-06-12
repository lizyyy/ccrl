package sqlancer.common.query;

import java.io.Closeable;
import java.sql.ResultSet;
import java.sql.SQLException;

public class SQLancerResultSet implements Closeable {

    ResultSet rs;
    private Runnable runnableEpilogue;

    public SQLancerResultSet(ResultSet rs) {
        this.rs = rs;
    }

    @Override
    public void close() {
        Throwable primary = null;
        try {
            if (runnableEpilogue != null) {
                runnableEpilogue.run();
            }
        } catch (RuntimeException | Error e) {
            primary = e;
        }
        try {
            rs.getStatement().close();
        } catch (SQLException e) {
            if (primary == null) {
                primary = new AssertionError(e);
            }
        } finally {
            try {
                rs.close();
            } catch (SQLException e) {
                if (primary == null) {
                    primary = new AssertionError(e);
                }
            }
        }
        if (primary instanceof RuntimeException) {
            throw (RuntimeException) primary;
        }
        if (primary instanceof Error) {
            throw (Error) primary;
        }
    }

    public boolean next() throws SQLException {
        return rs.next();
    }

    public int getInt(int i) throws SQLException {
        return rs.getInt(i);
    }

    public String getString(int i) throws SQLException {
        try {
            return rs.getString(i);
        } catch (NumberFormatException e) {
            throw new SQLException(e);
        }
    }

    public String getString(String colName) throws SQLException {
        return rs.getString(colName);
    }

    public int getInt(String colName) throws SQLException {
        return rs.getInt(colName);
    }

    public boolean isClosed() throws SQLException {
        return rs.isClosed();
    }

    public long getLong(int i) throws SQLException {
        return rs.getLong(i);
    }

    public String getType(int i) throws SQLException {
        return rs.getMetaData().getColumnTypeName(i);
    }

    public void registerEpilogue(Runnable runnableEpilogue) {
        this.runnableEpilogue = runnableEpilogue;
    }

}
