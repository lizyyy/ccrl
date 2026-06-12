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
            throw new IllegalArgumentException("Input sequence must not be null");
        }
        String value = String.valueOf(sequence);
        // Try JSON first
        try {
            return JacksonUtil.fromString(value, Map.class);
        } catch (Exception jsonEx) {
            // Fall back to hstore literal format: "key"=>"value", "key2"=>NULL
            return parseHstoreLiteral(value);
        }
    }

    /**
     * Parses a PostgreSQL hstore text representation into a {@link Map}.
     * <p>
     * Expected format: {@code "key1"=>"value1", "key2"=>NULL, "key3"=>"value with \"escapes\""}
     * <ul>
     *   <li>Keys and values are double-quoted strings with backslash escapes ({@code \"}, {@code \\}).</li>
     *   <li>Key-value pairs are separated by {@code =>}.</li>
     *   <li>Entries are separated by commas (optionally surrounded by whitespace).</li>
     *   <li>The literal token {@code NULL} (case-insensitive, unquoted) represents a null value.</li>
     * </ul>
     *
     * @param hstoreText the hstore text to parse
     * @return a {@link LinkedHashMap} preserving insertion order
     * @throws IllegalArgumentException if the input is not valid hstore text
     */
    static Map<String, String> parseHstoreLiteral(String hstoreText) {
        if (hstoreText == null) {
            throw new IllegalArgumentException("Hstore input must not be null");
        }
        String text = hstoreText.trim();
        if (text.isEmpty()) {
            return new LinkedHashMap<>();
        }

        Map<String, String> map = new LinkedHashMap<>();
        int pos = 0;
        int len = text.length();

        while (pos < len) {
            // Skip leading whitespace
            pos = skipWhitespace(text, pos);
            if (pos >= len) {
                break;
            }

            // --- Parse key (must be a double-quoted string) ---
            if (text.charAt(pos) != '"') {
                throw new IllegalArgumentException(
                    "Expected '\"' at position " + pos + " in hstore value: " + hstoreText
                );
            }
            int[] next = new int[1];
            String key = parseQuotedString(text, pos, next);
            pos = next[0];

            // --- Expect "=>" separator ---
            pos = skipWhitespace(text, pos);
            if (pos + 1 >= len || text.charAt(pos) != '=' || text.charAt(pos + 1) != '>') {
                throw new IllegalArgumentException(
                    "Expected '=>' at position " + pos + " in hstore value: " + hstoreText
                );
            }
            pos += 2;
            pos = skipWhitespace(text, pos);

            // --- Parse value: NULL (unquoted) or a double-quoted string ---
            String value;
            if (matchesNull(text, pos)) {
                value = null;
                pos += 4;
            } else if (pos < len && text.charAt(pos) == '"') {
                value = parseQuotedString(text, pos, next);
                pos = next[0];
            } else {
                throw new IllegalArgumentException(
                    "Expected '\"' or NULL at position " + pos + " in hstore value: " + hstoreText
                );
            }

            map.put(key, value);

            // --- Skip optional comma and whitespace between entries ---
            pos = skipWhitespace(text, pos);
            if (pos < len && text.charAt(pos) == ',') {
                pos++;
            }
        }

        return map;
    }

    private static int skipWhitespace(String s, int pos) {
        while (pos < s.length() && Character.isWhitespace(s.charAt(pos))) {
            pos++;
        }
        return pos;
    }

    private static boolean matchesNull(String s, int pos) {
        return pos + 4 <= s.length()
            && s.regionMatches(true, pos, "NULL", 0, 4)
            && (pos + 4 >= s.length() || !Character.isLetterOrDigit(s.charAt(pos + 4)));
    }

    /**
     * Parses a double-quoted string starting at {@code pos}, handling backslash escapes.
     * Writes the index immediately after the closing quote into {@code nextPos[0]}.
     */
    private static String parseQuotedString(String text, int pos, int[] nextPos) {
        StringBuilder sb = new StringBuilder();
        int i = pos + 1; // skip opening quote
        while (i < text.length()) {
            char c = text.charAt(i);
            if (c == '\\' && i + 1 < text.length()) {
                sb.append(text.charAt(i + 1));
                i += 2;
            } else if (c == '"') {
                nextPos[0] = i + 1;
                return sb.toString();
            } else {
                sb.append(c);
                i++;
            }
        }
        throw new IllegalArgumentException(
            "Unterminated quoted string starting at position " + pos + " in hstore value: " + text
        );
    }
}
