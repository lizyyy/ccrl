package com.dtstack.flink.sql.parse;

import com.dtstack.flink.sql.parser.CreateTableParser;
import com.dtstack.flink.sql.parser.SqlTree;
import org.junit.Test;

import java.util.Map;

import static org.junit.Assert.*;

public class CreateTableParserTest {

    private final CreateTableParser parser = CreateTableParser.newInstance();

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
        parser.verify(sql);
        parser.parseSql(sql, new SqlTree());
    }

    // --- valid cases based on real docs examples ---

    @Test
    public void parseConsoleSinkAndVerifyProps() {
        String sql = "CREATE TABLE MyResult(\n" +
                "  id varchar,\n" +
                "  name varchar\n" +
                ")WITH(\n" +
                "  type = 'console'\n" +
                ")";
        SqlTree sqlTree = new SqlTree();
        parser.parseSql(sql, sqlTree);

        CreateTableParser.SqlParserResult result =
                sqlTree.getPreDealTableMap().get("MyResult");
        assertNotNull(result);
        assertEquals("MyResult", result.getTableName());
        assertEquals("console", result.getPropMap().get("type"));
    }

    @Test
    public void parseKafkaSourceWithMultipleParams() {
        // based on docs/plugin/kafkaSource.md
        String sql = "CREATE TABLE kafkaSource(\n" +
                "  id varchar,\n" +
                "  name varchar\n" +
                ")WITH(\n" +
                "  type ='kafka10',\n" +
                "  bootstrapServers ='172.16.101.230:9092,172.16.101.231:9092',\n" +
                "  zookeeperQuorum ='172.16.101.230:2181/kafka',\n" +
                "  offsetReset ='latest',\n" +
                "  topic ='test_topic',\n" +
                "  groupId ='testGroup',\n" +
                "  parallelism ='1'\n" +
                ")";
        SqlTree sqlTree = new SqlTree();
        parser.parseSql(sql, sqlTree);

        Map<String, Object> props = sqlTree.getPreDealTableMap()
                .get("kafkaSource").getPropMap();
        assertEquals("kafka10", props.get("type"));
        // commas inside quotes must NOT be treated as parameter separators
        assertEquals("172.16.101.230:9092,172.16.101.231:9092",
                props.get("bootstrapServers"));
        assertEquals("172.16.101.230:2181/kafka", props.get("zookeeperQuorum"));
        assertEquals("latest", props.get("offsetReset"));
        assertEquals("test_topic", props.get("topic"));
        assertEquals("testGroup", props.get("groupId"));
    }

    @Test
    public void parseMysqlSideTable() {
        // based on docs/plugin/mysqlSide.md
        String sql = "CREATE TABLE sideTable(\n" +
                "  id INT,\n" +
                "  name VARCHAR,\n" +
                "  PRIMARY KEY(id),\n" +
                "  PERIOD FOR SYSTEM_TIME\n" +
                ")WITH(\n" +
                "  type ='mysql',\n" +
                "  url ='jdbc:mysql://172.16.10.204:3306/mqtest',\n" +
                "  userName ='dtstack',\n" +
                "  password ='1abc123',\n" +
                "  cache ='LRU',\n" +
                "  cacheSize ='10000',\n" +
                "  cacheTTLMs ='60000',\n" +
                "  parallelism ='1'\n" +
                ")";
        SqlTree sqlTree = new SqlTree();
        parser.parseSql(sql, sqlTree);

        Map<String, Object> props = sqlTree.getPreDealTableMap()
                .get("sideTable").getPropMap();
        assertEquals("mysql", props.get("type"));
        // equals inside quotes (jdbc url has no =, but verify the url is intact)
        assertEquals("jdbc:mysql://172.16.10.204:3306/mqtest", props.get("url"));
        assertEquals("LRU", props.get("cache"));
    }

    @Test
    public void parseKafkaSink() {
        // based on docs/plugin/kafkaSink.md
        String sql = "CREATE TABLE kafkaSink(\n" +
                "  id varchar,\n" +
                "  name varchar\n" +
                ")WITH(\n" +
                "  type ='kafka11',\n" +
                "  bootstrapServers ='ip:9092',\n" +
                "  topic ='sinkTopic',\n" +
                "  parallelism ='1'\n" +
                ")";
        SqlTree sqlTree = new SqlTree();
        parser.parseSql(sql, sqlTree);

        Map<String, Object> props = sqlTree.getPreDealTableMap()
                .get("kafkaSink").getPropMap();
        assertEquals("kafka11", props.get("type"));
        assertEquals("sinkTopic", props.get("topic"));
    }

    // --- case insensitivity ---

    @Test
    public void parseIsCaseInsensitive() {
        String sql = "create TABLE MyTable(\n" +
                "  id varchar\n" +
                ")with(\n" +
                "  TYPE = 'console'\n" +
                ")";
        SqlTree sqlTree = new SqlTree();
        parser.parseSql(sql, sqlTree);

        Map<String, Object> props = sqlTree.getPreDealTableMap()
                .get("MyTable").getPropMap();
        // keys preserve original case from SQL; value is 'console'
        assertEquals("console", props.get("TYPE"));
    }

    // --- quoted equals sign in value ---

    @Test
    public void parseValueContainingEquals() {
        String sql = "CREATE TABLE t1(\n" +
                "  id varchar\n" +
                ")WITH(\n" +
                "  type ='mysql',\n" +
                "  url ='jdbc:mysql://host/db?useSSL=true&autoReconnect=true'\n" +
                ")";
        SqlTree sqlTree = new SqlTree();
        parser.parseSql(sql, sqlTree);

        Map<String, Object> props = sqlTree.getPreDealTableMap()
                .get("t1").getPropMap();
        // splitIgnoreQuota('=') on the full pair splits at the FIRST '=',
        // so value keeps everything after the first '='
        assertEquals("jdbc:mysql://host/db?useSSL=true&autoReconnect=true",
                props.get("url"));
    }

    // --- error diagnostics ---

    @Test
    public void errorOnMissingEquals() {
        String sql = "CREATE TABLE bad_table(\n" +
                "  id varchar\n" +
                ")WITH(\n" +
                "  type = 'kafka10',\n" +
                "  topic\n" +
                ")";
        try {
            parser.parseSql(sql, new SqlTree());
            fail("expected IllegalStateException");
        } catch (IllegalStateException e) {
            String msg = e.getMessage();
            assertTrue("should mention table name, actual: " + msg,
                    msg.contains("bad_table"));
            assertTrue("should mention the offending fragment, actual: " + msg,
                    msg.contains("topic"));
            assertTrue("should suggest key='value' format, actual: " + msg,
                    msg.contains("no '=' found"));
        }
    }

    @Test
    public void errorOnMultipleEquals() {
        // unquoted value containing '=' causes split to return >2 parts
        String sql = "CREATE TABLE bad_table2(\n" +
                "  id varchar\n" +
                ")WITH(\n" +
                "  type = 'kafka10',\n" +
                "  url = jdbc:mysql://host/db?useSSL=true\n" +
                ")";
        try {
            parser.parseSql(sql, new SqlTree());
            fail("expected IllegalStateException");
        } catch (IllegalStateException e) {
            String msg = e.getMessage();
            assertTrue("should mention table name, actual: " + msg,
                    msg.contains("bad_table2"));
            assertTrue("should suggest wrapping in quotes, actual: " + msg,
                    msg.contains("multiple '='"));
            assertTrue("should suggest single quotes, actual: " + msg,
                    msg.contains("single quotes"));
        }
    }

    @Test
    public void errorMentionsCorrectFragment() {
        String sql = "CREATE TABLE my_sink(\n" +
                "  id varchar\n" +
                ")WITH(\n" +
                "  type = 'console',\n" +
                "  some_bare_param\n" +
                ")";
        try {
            parser.parseSql(sql, new SqlTree());
            fail("expected IllegalStateException");
        } catch (IllegalStateException e) {
            String msg = e.getMessage();
            assertTrue("should contain the bare param name, actual: " + msg,
                    msg.contains("some_bare_param"));
            assertTrue("should mention table name my_sink, actual: " + msg,
                    msg.contains("my_sink"));
        }
    }

    // --- verify does not match non-create-table sql ---

    @Test
    public void verifyReturnsFalseForNonCreateTable() {
        assertFalse(parser.verify("INSERT INTO t SELECT 1"));
        assertFalse(parser.verify("CREATE VIEW v AS SELECT 1"));
    }
}
