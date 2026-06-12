package com.dtstack.flink.sql.parse;

import com.dtstack.flink.sql.parser.FlinkPlanner;
import com.dtstack.flink.sql.parser.InsertSqlParser;
import com.dtstack.flink.sql.parser.SqlTree;
import org.apache.calcite.sql.SqlKind;
import org.apache.calcite.sql.SqlNode;
import org.apache.flink.table.planner.calcite.CalciteParser;
import org.junit.Test;
import org.junit.runner.RunWith;
import org.powermock.api.mockito.PowerMockito;
import org.powermock.core.classloader.annotations.PrepareForTest;
import org.powermock.modules.junit4.PowerMockRunner;

import java.util.List;

import static org.junit.Assert.assertEquals;
import static org.junit.Assert.assertFalse;
import static org.mockito.ArgumentMatchers.anyString;
import static org.mockito.Mockito.mock;
import static org.mockito.Mockito.when;


@RunWith(PowerMockRunner.class)
@PrepareForTest({FlinkPlanner.class, SqlKind.class})
public class InsertSqlParserTest {

    @Test
    public void parseSql() throws Exception {
        String sql = "insert into MyResult\n" +
                "    select\n" +
                "        t1.id AS id,\n" +
                "        t1.name AS name,\n" +
                "        t1.address AS address,\n" +
                "        t2.message AS message,\n" +
                "        t3.message as info\n" +
                "    from MyTable t1 \n" +
                "    join MyRedis t2\n" +
                "        on t1.id  = t2.id\n" +
                "    join redisSide t3\n" +
                "        on t1.id = t3.id";
        InsertSqlParser parser = InsertSqlParser.newInstance();
        parser.verify(sql);

        PowerMockito.mockStatic(FlinkPlanner.class);
        FlinkPlanner flinkPlanner = mock(FlinkPlanner.class);
        CalciteParser calciteParser = mock(CalciteParser.class);
        when(flinkPlanner.getParser()).thenReturn(calciteParser);

        SqlNode sqlNode = mock(SqlNode.class);
        when(calciteParser.parse(anyString())).thenReturn(sqlNode);

        SqlKind sqlKind = mock(SqlKind.class);
        when(sqlNode.getKind()).thenReturn(sqlKind);

        parser.parseSql(sql, new SqlTree());
    }

    /**
     * Regression: parsing two consecutive INSERT statements on the same parser instance
     * must not let the first statement's internal traversal state leak into the second.
     *
     * <p>The first INSERT's SELECT has a simple-identifier FROM clause, which in the
     * buggy version left the static {@code parentIsInsert} flag as {@code true}.
     * The second INSERT's SELECT then had {@code rebuildSelectNode} incorrectly applied,
     * mutating qualified column references ({@code t.col}) into explicit AS aliases.</p>
     */
    @Test
    public void testParseMultipleInsertsDoesNotLeakState() throws Exception {
        String sql1 = "insert into sink1 select t1.id, t1.name from MyTable1 t1";
        String sql2 = "insert into sink2 select t2.id, t2.name from MyTable2 t2";

        InsertSqlParser parser = InsertSqlParser.newInstance();
        SqlTree sqlTree = new SqlTree();
        parser.parseSql(sql1, sqlTree);
        parser.parseSql(sql2, sqlTree);

        List<InsertSqlParser.SqlParseResult> results = sqlTree.getExecSqlList();
        assertEquals(2, results.size());

        // Second INSERT must not have its columns rewritten with AS aliases
        // due to leftover parentIsInsert state from the first INSERT.
        String execSql2 = results.get(1).getExecSql();
        assertFalse("rebuildSelectNode should not be applied to the second INSERT — "
                + "got execSql: " + execSql2, execSql2.contains(" AS "));

        assertEquals("sink1", results.get(0).getTargetTableList().get(0));
        assertEquals("sink2", results.get(1).getTargetTableList().get(0));
    }

    /**
     * Regression: the static {@code parentIsInsert} field was shared across ALL instances,
     * so even a freshly created parser would inherit the dirty flag from a prior instance.
     */
    @Test
    public void testParseMultipleInsertsWithSeparateInstances() throws Exception {
        String sql1 = "insert into sink1 select t1.id, t1.name from MyTable1 t1";
        String sql2 = "insert into sink2 select t2.id, t2.name from MyTable2 t2";

        InsertSqlParser parser1 = InsertSqlParser.newInstance();
        SqlTree sqlTree = new SqlTree();
        parser1.parseSql(sql1, sqlTree);

        InsertSqlParser parser2 = InsertSqlParser.newInstance();
        parser2.parseSql(sql2, sqlTree);

        List<InsertSqlParser.SqlParseResult> results = sqlTree.getExecSqlList();
        assertEquals(2, results.size());

        String execSql2 = results.get(1).getExecSql();
        assertFalse("A new InsertSqlParser instance must not inherit state from a previous one — "
                + "got execSql: " + execSql2, execSql2.contains(" AS "));
    }
}
