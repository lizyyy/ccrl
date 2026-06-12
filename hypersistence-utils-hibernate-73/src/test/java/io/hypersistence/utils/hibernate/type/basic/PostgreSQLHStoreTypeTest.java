package io.hypersistence.utils.hibernate.type.basic;

import io.hypersistence.utils.hibernate.util.AbstractPostgreSQLIntegrationTest;
import org.hibernate.Session;
import org.hibernate.annotations.NaturalId;
import org.hibernate.annotations.Type;
import org.junit.Test;

import jakarta.persistence.*;
import javax.sql.DataSource;
import java.sql.Connection;
import java.sql.SQLException;
import java.sql.Statement;
import java.util.HashMap;
import java.util.Map;

import static org.junit.Assert.assertEquals;
import static org.junit.Assert.assertNull;
import static org.junit.Assert.assertTrue;
import static org.junit.Assert.fail;

/**
 * @author Edgar Asatryan
 * @author Vlad Mihalcea
 */
public class PostgreSQLHStoreTypeTest extends AbstractPostgreSQLIntegrationTest {

    @Override
    protected Class<?>[] entities() {
        return new Class<?>[]{
            Book.class
        };
    }

    @Override
    protected void beforeInit() {
        executeStatement("CREATE EXTENSION IF NOT EXISTS hstore");
    }

    @Test
    public void test() {

        doInJPA(entityManager -> {
            Book book = new Book();
            book.setIsbn("978-9730228236");
            book.getProperties().put("title", "High-Performance Java Persistence");
            book.getProperties().put("author", "Vlad Mihalcea");
            book.getProperties().put("publisher", "Amazon");
            book.getProperties().put("price", "$44.95");
            
            entityManager.persist(book);
        });

        doInJPA(entityManager -> {
            Book book = entityManager.unwrap(Session.class)
                .bySimpleNaturalId(Book.class)
                .load("978-9730228236");

            assertEquals("High-Performance Java Persistence", book.getProperties().get("title"));
            assertEquals("Vlad Mihalcea", book.getProperties().get("author"));
        });
    }

    @Test
    public void testFromStringValueWithHStoreLiteral() {
        Map<String, String> result = PostgreSQLHStoreType.INSTANCE.fromStringValue(
            "\"title\"=>\"High-Performance Java Persistence\", \"author\"=>\"Vlad Mihalcea\""
        );
        assertEquals(2, result.size());
        assertEquals("High-Performance Java Persistence", result.get("title"));
        assertEquals("Vlad Mihalcea", result.get("author"));
    }

    @Test
    public void testFromStringValueWithEscapedQuotes() {
        Map<String, String> result = PostgreSQLHStoreType.INSTANCE.fromStringValue(
            "\"k\\\"ey\"=>\"val\\\"ue\""
        );
        assertEquals(1, result.size());
        assertEquals("val\"ue", result.get("k\"ey"));
    }

    @Test
    public void testFromStringValueWithEscapedBackslash() {
        Map<String, String> result = PostgreSQLHStoreType.INSTANCE.fromStringValue(
            "\"k\\\\ey\"=>\"v\\\\al\""
        );
        assertEquals(1, result.size());
        assertEquals("v\\al", result.get("k\\ey"));
    }

    @Test
    public void testFromStringValueWithNullValue() {
        Map<String, String> result = PostgreSQLHStoreType.INSTANCE.fromStringValue(
            "\"key1\"=>\"value1\", \"key2\"=>NULL, \"key3\"=>\"value3\""
        );
        assertEquals(3, result.size());
        assertEquals("value1", result.get("key1"));
        assertTrue(result.containsKey("key2"));
        assertNull(result.get("key2"));
        assertEquals("value3", result.get("key3"));
    }

    @Test
    public void testFromStringValueWithCommaInValue() {
        Map<String, String> result = PostgreSQLHStoreType.INSTANCE.fromStringValue(
            "\"tags\"=>\"a, b, c\", \"note\"=>\"hello, world\""
        );
        assertEquals(2, result.size());
        assertEquals("a, b, c", result.get("tags"));
        assertEquals("hello, world", result.get("note"));
    }

    @Test
    public void testFromStringValueWithJsonInput() {
        Map<String, String> result = PostgreSQLHStoreType.INSTANCE.fromStringValue(
            "{\"title\":\"High-Performance Java Persistence\"}"
        );
        assertEquals(1, result.size());
        assertEquals("High-Performance Java Persistence", result.get("title"));
    }

    @Test
    public void testFromStringValueWithEmptyHStore() {
        Map<String, String> result = PostgreSQLHStoreType.INSTANCE.fromStringValue("");
        assertTrue(result.isEmpty());
    }

    @Entity(name = "Book")
    @Table(name = "book")
    public static class Book {

        @Id
        @GeneratedValue
        private Long id;

        @NaturalId
        @Column(length = 15)
        private String isbn;

        @Type(PostgreSQLHStoreType.class)
        @Column(columnDefinition = "hstore")
        private Map<String, String> properties = new HashMap<>();

        public String getIsbn() {
            return isbn;
        }

        public void setIsbn(String isbn) {
            this.isbn = isbn;
        }

        public Map<String, String> getProperties() {
            return properties;
        }

        public void setProperties(Map<String, String> properties) {
            this.properties = properties;
        }
    }
}