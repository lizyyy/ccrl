package io.hypersistence.utils.hibernate.type.basic;

import org.junit.Test;

import java.util.Map;

import static org.junit.Assert.assertEquals;
import static org.junit.Assert.assertNull;
import static org.junit.Assert.assertTrue;

/**
 * Unit tests for {@link PostgreSQLHStoreType#fromStringValue(CharSequence)}
 * covering both JSON and PostgreSQL hstore literal input formats.
 */
public class PostgreSQLHStoreTypeFromStringValueTest {

    private final PostgreSQLHStoreType type = PostgreSQLHStoreType.INSTANCE;

    // ---------------------------------------------------------------- JSON

    @Test
    public void testFromJsonString() {
        Map result = type.fromStringValue("{\"title\":\"High-Performance Java Persistence\",\"price\":\"$44.95\"}");
        assertEquals("High-Performance Java Persistence", result.get("title"));
        assertEquals("$44.95", result.get("price"));
    }

    @Test
    public void testFromEmptyJsonObject() {
        Map result = type.fromStringValue("{}");
        assertTrue(result.isEmpty());
    }

    // --------------------------------------------------- hstore literal

    @Test
    public void testFromHstoreLiteral() {
        Map<String, String> result = type.fromStringValue(
            "\"title\"=>\"High-Performance Java Persistence\", \"author\"=>\"Vlad Mihalcea\""
        );
        assertEquals("High-Performance Java Persistence", result.get("title"));
        assertEquals("Vlad Mihalcea", result.get("author"));
    }

    @Test
    public void testFromHstoreLiteralEmptyInput() {
        Map<String, String> result = type.fromStringValue("");
        assertTrue(result.isEmpty());
    }

    @Test
    public void testFromHstoreLiteralSingleEntry() {
        Map<String, String> result = type.fromStringValue("\"key\"=>\"value\"");
        assertEquals(1, result.size());
        assertEquals("value", result.get("key"));
    }

    // ------------------------------------------------------------ NULL

    @Test
    public void testFromHstoreLiteralNullValue() {
        Map<String, String> result = type.fromStringValue("\"key1\"=>NULL, \"key2\"=>\"value2\"");
        assertNull(result.get("key1"));
        assertEquals("value2", result.get("key2"));
    }

    @Test
    public void testFromHstoreLiteralNullCaseInsensitive() {
        Map<String, String> result = type.fromStringValue("\"a\"=>null, \"b\"=>Null");
        assertNull(result.get("a"));
        assertNull(result.get("b"));
    }

    @Test
    public void testFromHstoreLiteralOnlyNull() {
        Map<String, String> result = type.fromStringValue("\"only\"=>NULL");
        assertEquals(1, result.size());
        assertNull(result.get("only"));
    }

    // -------------------------------------------------------- escapes

    @Test
    public void testFromHstoreLiteralEscapedQuote() {
        Map<String, String> result = type.fromStringValue("\"key\"=>\"value with \\\"quotes\\\"\"");
        assertEquals("value with \"quotes\"", result.get("key"));
    }

    @Test
    public void testFromHstoreLiteralEscapedBackslash() {
        Map<String, String> result = type.fromStringValue("\"path\"=>\"C:\\\\Users\\\\vlad\"");
        assertEquals("C:\\Users\\vlad", result.get("path"));
    }

    @Test
    public void testFromHstoreLiteralEscapedQuoteInKey() {
        Map<String, String> result = type.fromStringValue("\"key \\\"with\\\" quotes\"=>\"value\"");
        assertEquals("value", result.get("key \"with\" quotes"));
    }

    // --------------------------------------------------------- commas

    @Test
    public void testFromHstoreLiteralCommaInValue() {
        Map<String, String> result = type.fromStringValue(
            "\"tags\"=>\"java, hibernate, postgresql\""
        );
        assertEquals("java, hibernate, postgresql", result.get("tags"));
    }

    @Test
    public void testFromHstoreLiteralCommaInKey() {
        Map<String, String> result = type.fromStringValue(
            "\"key,with,commas\"=>\"value\""
        );
        assertEquals("value", result.get("key,with,commas"));
    }

    @Test
    public void testFromHstoreLiteralMultipleEntriesNoSpaces() {
        Map<String, String> result = type.fromStringValue(
            "\"a\"=>\"1\",\"b\"=>\"2\",\"c\"=>\"3\""
        );
        assertEquals(3, result.size());
        assertEquals("1", result.get("a"));
        assertEquals("2", result.get("b"));
        assertEquals("3", result.get("c"));
    }

    // ---------------------------------------------------- error cases

    @Test(expected = IllegalArgumentException.class)
    public void testFromHstoreLiteralUnterminatedString() {
        type.fromStringValue("\"key\"=>\"unterminated");
    }

    @Test(expected = IllegalArgumentException.class)
    public void testFromHstoreLiteralMissingArrow() {
        type.fromStringValue("\"key\" \"value\"");
    }

    @Test(expected = IllegalArgumentException.class)
    public void testFromHstoreLiteralGarbageInput() {
        type.fromStringValue("not-a-json-nor-hstore");
    }

    // ----------------------------------------------------- null input

    @Test(expected = IllegalArgumentException.class)
    public void testFromStringValueNull() {
        type.fromStringValue(null);
    }
}
