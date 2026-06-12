package com.dtstack.flink.sql.parse;

import com.dtstack.flink.sql.parser.CreateTableParser;
import com.dtstack.flink.sql.parser.SqlTree;
import org.junit.Test;

import java.util.Map;

import static org.junit.Assert.assertEquals;
import static org.junit.Assert.assertNotNull;
import static org.junit.Assert.assertTrue;

public class CreateTableParserTest {

    private final CreateTableParser parser = CreateTableParser.newInstance();

    // ---- helper ----

    private CreateTableParser.SqlParserResult parse(String sql) {
        assertTrue("SQL should be verified as valid CREATE TABLE", parser.verify(sql));
        SqlTree sqlTree = new SqlTree();
        parser.parseSql(sql, sqlTree);
        assertEquals("Exactly one table should be parsed", 1, sqlTree.getPreDealTableMap().size());
        return sqlTree.getPreDealTableMap().values().iterator().next();
    }

    // ---- original test (preserved, with assertions added) ----

    @Test
    public void parseSql() {
        String sql = "CREATE TABLE MyResult(\n" +
                "        id varchar,\n" +
                "        name varchar,\n" +
                "        address varchar,\n" +
                "        message varchar,\n" +
                "        info varchar\n" +
                ")WITH(\n" +
                "        type = 'console'\n" +
                ");";
        CreateTableParser parser = CreateTableParser.newInstance();
        assertTrue(parser.verify(sql));
        SqlTree sqlTree = new SqlTree();
        parser.parseSql(sql, sqlTree);

        CreateTableParser.SqlParserResult result = sqlTree.getPreDealTableMap().get("MyResult");
        assertNotNull(result);
        assertEquals("MyResult", result.getTableName());
        assertEquals("console", result.getPropMap().get("type"));
    }

    // ---- regression tests for WITH property parsing ----

    @Test
    public void testValueContainingEqualsInSingleQuotes() {
        // JDBC URL with '=' inside a single-quoted value
        String sql = "CREATE TABLE t (\n" +
                "  id INT\n" +
                ") WITH (\n" +
                "  type = 'mysql',\n" +
                "  url = 'jdbc:mysql://host:3306/db?user=root&password=abc'\n" +
                ")";
        CreateTableParser.SqlParserResult result = parse(sql);
        assertEquals("t", result.getTableName());
        Map<String, Object> props = result.getPropMap();
        assertEquals("mysql", props.get("type"));
        assertEquals("jdbc:mysql://host:3306/db?user=root&password=abc", props.get("url"));
    }

    @Test
    public void testValueContainingParenthesesInSingleQuotes() {
        String sql = "CREATE TABLE t (\n" +
                "  id INT\n" +
                ") WITH (\n" +
                "  type = 'kafka',\n" +
                "  topic = 'test(a,b)',\n" +
                "  bootstrap = 'host:9092'\n" +
                ")";
        CreateTableParser.SqlParserResult result = parse(sql);
        Map<String, Object> props = result.getPropMap();
        assertEquals("kafka", props.get("type"));
        assertEquals("test(a,b)", props.get("topic"));
        assertEquals("host:9092", props.get("bootstrap"));
    }

    @Test
    public void testValueContainingCommasInSingleQuotes() {
        String sql = "CREATE TABLE t (\n" +
                "  id INT\n" +
                ") WITH (\n" +
                "  type = 'kafka',\n" +
                "  bootstrap.servers = 'host1:9092,host2:9092,host3:9092'\n" +
                ")";
        CreateTableParser.SqlParserResult result = parse(sql);
        Map<String, Object> props = result.getPropMap();
        assertEquals("kafka", props.get("type"));
        assertEquals("host1:9092,host2:9092,host3:9092", props.get("bootstrap.servers"));
    }

    @Test
    public void testValueContainingMixedSpecialCharsInSingleQuotes() {
        // A value with parentheses, commas, AND equals signs — all inside quotes
        String sql = "CREATE TABLE t (\n" +
                "  id INT\n" +
                ") WITH (\n" +
                "  type = 'custom',\n" +
                "  config = 'fn(a=1,b=2)',\n" +
                "  other = 'plain'\n" +
                ")";
        CreateTableParser.SqlParserResult result = parse(sql);
        Map<String, Object> props = result.getPropMap();
        assertEquals("custom", props.get("type"));
        assertEquals("fn(a=1,b=2)", props.get("config"));
        assertEquals("plain", props.get("other"));
    }

    @Test
    public void testUnquotedValueWithEquals() {
        // Unquoted value containing '=' — should NOT throw Format error
        String sql = "CREATE TABLE t (\n" +
                "  id INT\n" +
                ") WITH (\n" +
                "  type = console,\n" +
                "  url = jdbc:mysql://host?a=1&b=2\n" +
                ")";
        CreateTableParser.SqlParserResult result = parse(sql);
        Map<String, Object> props = result.getPropMap();
        assertEquals("console", props.get("type"));
        assertEquals("jdbc:mysql://host?a=1&b=2", props.get("url"));
    }

    @Test
    public void testMultilineSql() {
        // Multiline SQL with newlines — should work with DOTALL regex
        String sql = "CREATE TABLE MySink (\n" +
                "  id INT,\n" +
                "  name VARCHAR\n" +
                ")\n" +
                "WITH (\n" +
                "  type = 'console',\n" +
                "  parallelism = '1'\n" +
                ")";
        CreateTableParser.SqlParserResult result = parse(sql);
        assertEquals("MySink", result.getTableName());
        Map<String, Object> props = result.getPropMap();
        assertEquals("console", props.get("type"));
        assertEquals("1", props.get("parallelism"));
    }

    @Test
    public void testSingleLineSql() {
        // Single-line SQL (no newlines)
        String sql = "CREATE TABLE t (id INT) WITH (type = 'console', parallelism = '1')";
        CreateTableParser.SqlParserResult result = parse(sql);
        assertEquals("t", result.getTableName());
        assertEquals("console", result.getPropMap().get("type"));
        assertEquals("1", result.getPropMap().get("parallelism"));
    }

    @Test
    public void testQuotedKeys() {
        // Keys wrapped in single quotes — should be stripped
        String sql = "CREATE TABLE t (\n" +
                "  id INT\n" +
                ") WITH (\n" +
                "  'type' = 'console',\n" +
                "  'parallelism' = '1'\n" +
                ")";
        CreateTableParser.SqlParserResult result = parse(sql);
        Map<String, Object> props = result.getPropMap();
        assertEquals("console", props.get("type"));
        assertEquals("1", props.get("parallelism"));
    }

    @Test
    public void testDoubleQuotedKeysAndValues() {
        // Keys and values wrapped in double quotes — should be stripped
        String sql = "CREATE TABLE t (\n" +
                "  id INT\n" +
                ") WITH (\n" +
                "  \"type\" = \"console\",\n" +
                "  \"url\" = \"jdbc:mysql://host?a=1\"\n" +
                ")";
        CreateTableParser.SqlParserResult result = parse(sql);
        Map<String, Object> props = result.getPropMap();
        assertEquals("console", props.get("type"));
        assertEquals("jdbc:mysql://host?a=1", props.get("url"));
    }

    @Test
    public void testColumnDefinitionWithDecimalType() {
        // Column definition with DECIMAL(10,2) — parentheses inside columns
        String sql = "CREATE TABLE t (\n" +
                "  id DECIMAL(10,2),\n" +
                "  name VARCHAR(100)\n" +
                ") WITH (\n" +
                "  type = 'console'\n" +
                ")";
        CreateTableParser.SqlParserResult result = parse(sql);
        assertEquals("t", result.getTableName());
        assertEquals("console", result.getPropMap().get("type"));
        // Verify the fields info contains the DECIMAL definition
        assertTrue(result.getFieldsInfoStr().contains("DECIMAL(10,2)"));
        assertTrue(result.getFieldsInfoStr().contains("VARCHAR(100)"));
    }

    @Test
    public void testSqlWithTrailingSemicolon() {
        // SQL with trailing semicolon — should still parse correctly
        String sql = "CREATE TABLE t (id INT) WITH (type = 'console');";
        CreateTableParser.SqlParserResult result = parse(sql);
        assertEquals("t", result.getTableName());
        assertEquals("console", result.getPropMap().get("type"));
    }

    @Test
    public void testCaseInsensitiveKeywords() {
        // Mixed case: Create, Table, With
        String sql = "Create Table MyTable (id INT) With (type = 'console')";
        CreateTableParser.SqlParserResult result = parse(sql);
        assertEquals("MyTable", result.getTableName());
        assertEquals("console", result.getPropMap().get("type"));
    }

    @Test
    public void testValueWithNestedSqlExpression() {
        // Value containing a full SQL expression with parentheses
        String sql = "CREATE TABLE t (\n" +
                "  id INT\n" +
                ") WITH (\n" +
                "  type = 'custom',\n" +
                "  sql = 'SELECT * FROM src WHERE fn(a, b) = 1'\n" +
                ")";
        CreateTableParser.SqlParserResult result = parse(sql);
        Map<String, Object> props = result.getPropMap();
        assertEquals("custom", props.get("type"));
        assertEquals("SELECT * FROM src WHERE fn(a, b) = 1", props.get("sql"));
    }

    @Test
    public void testValueWithJsonContent() {
        // Value containing JSON-like content with braces, colons, commas
        String sql = "CREATE TABLE t (\n" +
                "  id INT\n" +
                ") WITH (\n" +
                "  type = 'custom',\n" +
                "  schema = '{\"key\": \"value\", \"num\": 1}'\n" +
                ")";
        CreateTableParser.SqlParserResult result = parse(sql);
        Map<String, Object> props = result.getPropMap();
        assertEquals("custom", props.get("type"));
        assertEquals("{\"key\": \"value\", \"num\": 1}", props.get("schema"));
    }

    @Test
    public void testManyProperties() {
        // Many properties with various special characters
        String sql = "CREATE TABLE t (\n" +
                "  id INT\n" +
                ") WITH (\n" +
                "  type = 'kafka',\n" +
                "  topic = 'my-topic',\n" +
                "  bootstrap.servers = 'host1:9092,host2:9092',\n" +
                "  'group.id' = 'my-group',\n" +
                "  parallelism = '3',\n" +
                "  timezone = 'Asia/Shanghai'\n" +
                ")";
        CreateTableParser.SqlParserResult result = parse(sql);
        Map<String, Object> props = result.getPropMap();
        assertEquals("kafka", props.get("type"));
        assertEquals("my-topic", props.get("topic"));
        assertEquals("host1:9092,host2:9092", props.get("bootstrap.servers"));
        assertEquals("my-group", props.get("group.id"));
        assertEquals("3", props.get("parallelism"));
        assertEquals("Asia/Shanghai", props.get("timezone"));
    }
}
