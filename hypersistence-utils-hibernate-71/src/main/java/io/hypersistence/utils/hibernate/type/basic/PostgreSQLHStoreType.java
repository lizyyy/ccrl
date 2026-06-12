package io.hypersistence.utils.hibernate.type.basic;

import io.hypersistence.utils.hibernate.type.ImmutableType;
import io.hypersistence.utils.hibernate.type.json.internal.JacksonUtil;
import io.hypersistence.utils.hibernate.type.util.Configuration;
import org.hibernate.HibernateException;
import org.hibernate.engine.spi.SharedSessionContractImplementor;

import java.sql.PreparedStatement;
import java.sql.ResultSet;
import java.sql.SQLException;
import java.sql.Types;
import java.util.LinkedHashMap;
import java.util.Map;

/**
 * Maps a {@link Map} object type to a PostgreSQL <a href="https://www.postgresql.org/docs/current/hstore.html">hstore</a>
 * column type.
 * <p>
 * For more details about how to use it,
 * check out <a href="https://vladmihalcea.com/map-postgresql-hstore-jpa-entity-property-hibernate/">this article</a>
 * on <a href="https://vladmihalcea.com/">vladmihalcea.com</a>.
 *
 * @author Edgar Asatryan
 * @author Vlad Mihalcea
 */
public class PostgreSQLHStoreType extends ImmutableType<Map> {

    public static final PostgreSQLHStoreType INSTANCE = new PostgreSQLHStoreType();

    public PostgreSQLHStoreType() {
        super(Map.class);
    }

    public PostgreSQLHStoreType(org.hibernate.type.spi.TypeBootstrapContext typeBootstrapContext) {
        super(Map.class, new Configuration(typeBootstrapContext.getConfigurationSettings()));
    }

    @Override
    public int getSqlType() {
        return Types.OTHER;
    }

    @Override
    protected Map get(ResultSet rs, int position, SharedSessionContractImplementor session, Object owner) throws SQLException {
        return (Map) rs.getObject(position);
    }

    @Override
    protected void set(PreparedStatement st, Map value, int index, SharedSessionContractImplementor session) throws SQLException {
        st.setObject(index, value);
    }

    @Override
    public Map fromStringValue(CharSequence sequence) throws HibernateException {
        if (sequence == null) {
            return null;
        }
        String str = sequence.toString();
        try {
            return JacksonUtil.fromString(str, Map.class);
        } catch (Exception e) {
            return parseHStore(str);
        }
    }

    private Map<String, String> parseHStore(String value) {
        Map<String, String> map = new LinkedHashMap<>();
        if (value.isEmpty()) {
            return map;
        }
        int pos = 0;
        int len = value.length();
        while (pos < len) {
            pos = skipWhitespace(value, pos, len);
            if (pos >= len) break;

            if (value.charAt(pos) != '"') {
                throw hstoreParseError(value);
            }
            pos++;
            StringBuilder key = new StringBuilder();
            pos = readQuotedString(value, pos, len, key);

            pos = skipWhitespace(value, pos, len);
            if (pos + 1 >= len || value.charAt(pos) != '=' || value.charAt(pos + 1) != '>') {
                throw hstoreParseError(value);
            }
            pos += 2;
            pos = skipWhitespace(value, pos, len);

            String val;
            if (pos + 4 <= len && value.substring(pos, pos + 4).equals("NULL")) {
                boolean isNullLiteral = (pos + 4 >= len) ||
                    value.charAt(pos + 4) == ',' ||
                    Character.isWhitespace(value.charAt(pos + 4));
                if (isNullLiteral) {
                    val = null;
                    pos += 4;
                } else {
                    throw hstoreParseError(value);
                }
            } else {
                if (pos >= len || value.charAt(pos) != '"') {
                    throw hstoreParseError(value);
                }
                pos++;
                StringBuilder valBuilder = new StringBuilder();
                pos = readQuotedString(value, pos, len, valBuilder);
                val = valBuilder.toString();
            }

            map.put(key.toString(), val);

            pos = skipWhitespace(value, pos, len);
            if (pos < len) {
                if (value.charAt(pos) == ',') {
                    pos++;
                } else {
                    throw hstoreParseError(value);
                }
            }
        }
        return map;
    }

    private int readQuotedString(String value, int pos, int len, StringBuilder sb) {
        while (pos < len) {
            char c = value.charAt(pos);
            if (c == '"') {
                return pos + 1;
            }
            if (c == '\\' && pos + 1 < len) {
                pos++;
                sb.append(value.charAt(pos));
            } else {
                sb.append(c);
            }
            pos++;
        }
        throw hstoreParseError(value);
    }

    private int skipWhitespace(String value, int pos, int len) {
        while (pos < len && Character.isWhitespace(value.charAt(pos))) {
            pos++;
        }
        return pos;
    }

    private IllegalArgumentException hstoreParseError(String value) {
        return new IllegalArgumentException(
            String.format("Could not transform the [%s] value to a Map!", value)
        );
    }
}
