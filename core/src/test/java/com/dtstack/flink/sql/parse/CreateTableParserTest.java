package com.dtstack.flink.sql.parse;

import com.dtstack.flink.sql.parser.CreateTableParser;
import com.dtstack.flink.sql.parser.SqlTree;
import org.junit.Assert;
import org.junit.Test;

import java.util.Map;

public class CreateTableParserTest {

    @Test
    public void parseSql(){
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
        parser.verify(sql);
        parser.parseSql(sql, new SqlTree());
    }

    @Test
    public void testSimpleProps() {
        String sql = "CREATE TABLE MyTable (id INT, name VARCHAR) WITH (type = 'console', parallelism = '1')";
        CreateTableParser parser = CreateTableParser.newInstance();
        Assert.assertTrue(parser.verify(sql));

        SqlTree sqlTree = new SqlTree();
        parser.parseSql(sql, sqlTree);
        Map<String, Object> props = sqlTree.getPreDealTableMap().get("MyTable").getPropMap();
        Assert.assertEquals("console", props.get("type"));
        Assert.assertEquals("1", props.get("parallelism"));
    }

    @Test
    public void testValueWithEquals() {
        String sql = "CREATE TABLE MyTable (id INT) WITH (type = 'mysql', url = 'jdbc:mysql://host:3306/db?useSSL=false&characterEncoding=utf8')";
        CreateTableParser parser = CreateTableParser.newInstance();
        Assert.assertTrue(parser.verify(sql));

        SqlTree sqlTree = new SqlTree();
        parser.parseSql(sql, sqlTree);
        Map<String, Object> props = sqlTree.getPreDealTableMap().get("MyTable").getPropMap();
        Assert.assertEquals("mysql", props.get("type"));
        Assert.assertEquals("jdbc:mysql://host:3306/db?useSSL=false&characterEncoding=utf8", props.get("url"));
    }

    @Test
    public void testValueWithMultipleEquals() {
        String sql = "CREATE TABLE MyTable (id INT) WITH (type = 'mysql', url = 'jdbc:mysql://host:3306/db?a=1&b=2&c=3')";
        CreateTableParser parser = CreateTableParser.newInstance();
        Assert.assertTrue(parser.verify(sql));

        SqlTree sqlTree = new SqlTree();
        parser.parseSql(sql, sqlTree);
        Map<String, Object> props = sqlTree.getPreDealTableMap().get("MyTable").getPropMap();
        Assert.assertEquals("jdbc:mysql://host:3306/db?a=1&b=2&c=3", props.get("url"));
    }

    @Test
    public void testValueWithParentheses() {
        String sql = "CREATE TABLE MyTable (id INT) WITH (type = 'kafka', schema = 'ROW(id INT, name VARCHAR)')";
        CreateTableParser parser = CreateTableParser.newInstance();
        Assert.assertTrue(parser.verify(sql));

        SqlTree sqlTree = new SqlTree();
        parser.parseSql(sql, sqlTree);
        Map<String, Object> props = sqlTree.getPreDealTableMap().get("MyTable").getPropMap();
        Assert.assertEquals("kafka", props.get("type"));
        Assert.assertEquals("ROW(id INT, name VARCHAR)", props.get("schema"));
    }

    @Test
    public void testValueWithCommasInQuotes() {
        String sql = "CREATE TABLE MyTable (id INT) WITH (type = 'kafka', bootstrapServers = 'host1:9092,host2:9092,host3:9092')";
        CreateTableParser parser = CreateTableParser.newInstance();
        Assert.assertTrue(parser.verify(sql));

        SqlTree sqlTree = new SqlTree();
        parser.parseSql(sql, sqlTree);
        Map<String, Object> props = sqlTree.getPreDealTableMap().get("MyTable").getPropMap();
        Assert.assertEquals("host1:9092,host2:9092,host3:9092", props.get("bootstrapServers"));
    }

    @Test
    public void testValueWithParensEqualsAndCommas() {
        String sql = "CREATE TABLE MyTable (id INT) WITH (type = 'kafka', schema = 'ROW(id INT, params MAP(STRING,STRING))', url = 'jdbc:mysql://host:3306/db?useSSL=false')";
        CreateTableParser parser = CreateTableParser.newInstance();
        Assert.assertTrue(parser.verify(sql));

        SqlTree sqlTree = new SqlTree();
        parser.parseSql(sql, sqlTree);
        Map<String, Object> props = sqlTree.getPreDealTableMap().get("MyTable").getPropMap();
        Assert.assertEquals("kafka", props.get("type"));
        Assert.assertEquals("ROW(id INT, params MAP(STRING,STRING))", props.get("schema"));
        Assert.assertEquals("jdbc:mysql://host:3306/db?useSSL=false", props.get("url"));
    }

    @Test
    public void testValueWithNestedParentheses() {
        String sql = "CREATE TABLE MyTable (id INT) WITH (type = 'kafka', schema = 'ROW(id INT, detail ROW(a INT, b VARCHAR))')";
        CreateTableParser parser = CreateTableParser.newInstance();
        Assert.assertTrue(parser.verify(sql));

        SqlTree sqlTree = new SqlTree();
        parser.parseSql(sql, sqlTree);
        Map<String, Object> props = sqlTree.getPreDealTableMap().get("MyTable").getPropMap();
        Assert.assertEquals("ROW(id INT, detail ROW(a INT, b VARCHAR))", props.get("schema"));
    }

    @Test
    public void testValueWithEqualsInsideParentheses() {
        String sql = "CREATE TABLE MyTable (id INT) WITH (type = 'kafka', filter = 'fn(x=1,y=2)')";
        CreateTableParser parser = CreateTableParser.newInstance();
        Assert.assertTrue(parser.verify(sql));

        SqlTree sqlTree = new SqlTree();
        parser.parseSql(sql, sqlTree);
        Map<String, Object> props = sqlTree.getPreDealTableMap().get("MyTable").getPropMap();
        Assert.assertEquals("fn(x=1,y=2)", props.get("filter"));
    }

    @Test
    public void testUnquotedValueWithEquals() {
        String sql = "CREATE TABLE MyTable (id INT) WITH (type = mysql, url = jdbc:mysql://host:3306/db?useSSL=false&characterEncoding=utf8)";
        CreateTableParser parser = CreateTableParser.newInstance();
        Assert.assertTrue(parser.verify(sql));

        SqlTree sqlTree = new SqlTree();
        parser.parseSql(sql, sqlTree);
        Map<String, Object> props = sqlTree.getPreDealTableMap().get("MyTable").getPropMap();
        Assert.assertEquals("mysql", props.get("type"));
        Assert.assertEquals("jdbc:mysql://host:3306/db?useSSL=false&characterEncoding=utf8", props.get("url"));
    }

    @Test
    public void testFieldsWithNestedParens() {
        String sql = "CREATE TABLE MyTable (id INT, data ARRAY(ROW(a INT, b INT))) WITH (type = 'kafka')";
        CreateTableParser parser = CreateTableParser.newInstance();
        Assert.assertTrue(parser.verify(sql));

        SqlTree sqlTree = new SqlTree();
        parser.parseSql(sql, sqlTree);
        Map<String, Object> props = sqlTree.getPreDealTableMap().get("MyTable").getPropMap();
        Assert.assertEquals("kafka", props.get("type"));
    }
}
