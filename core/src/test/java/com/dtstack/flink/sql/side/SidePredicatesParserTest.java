package com.dtstack.flink.sql.side;

import com.google.common.collect.Lists;
import org.apache.calcite.sql.SqlBasicCall;
import org.apache.calcite.sql.SqlCharStringLiteral;
import org.apache.calcite.sql.SqlIdentifier;
import org.apache.calcite.sql.SqlKind;
import org.apache.calcite.sql.SqlLiteral;
import org.apache.calcite.sql.SqlNode;
import org.apache.calcite.sql.SqlOperator;
import org.apache.calcite.util.NlsString;
import org.apache.flink.calcite.shaded.com.google.common.collect.ImmutableList;
import org.junit.Assert;
import org.junit.Test;

import java.lang.reflect.Method;
import java.util.List;

import static org.mockito.Mockito.mock;
import static org.mockito.Mockito.when;

public class SidePredicatesParserTest {

    private SidePredicatesParser sidePredicatesParser = new SidePredicatesParser();

    @Test
    public void testFillPredicateInfoToList() throws Exception {
        Method method = SidePredicatesParser.class.getDeclaredMethod("fillPredicateInfoToList", SqlBasicCall.class, List.class, String.class, SqlKind.class, int.class, int.class);
        method.setAccessible(true);
        SqlBasicCall sqlBasicCall = mock(SqlBasicCall.class);
        SqlIdentifier sqlNode = mock(SqlIdentifier.class);
        when(sqlNode.getKind()).thenReturn(SqlKind.IDENTIFIER);
        when(sqlNode.toString()).thenReturn("2");
        sqlNode.names = ImmutableList.copyOf(Lists.newArrayList("a", "b"));
        when(sqlBasicCall.getOperands()).thenReturn(new SqlNode[]{sqlNode});

        method.invoke(sidePredicatesParser, sqlBasicCall, Lists.newArrayList(), "a", SqlKind.IN, 0, 0);
    }

    @Test
    public void testRemoveCoding() throws Exception {
        Method method = SidePredicatesParser.class.getDeclaredMethod("removeCoding", SqlCharStringLiteral.class);
        method.setAccessible(true);
        SqlCharStringLiteral stringLiteral = mock(SqlCharStringLiteral.class);
        when(stringLiteral.getNlsString()).thenReturn(new NlsString("甲", "UTF16", null));

        String val = (String) method.invoke(sidePredicatesParser, stringLiteral);
        Assert.assertEquals("'甲'", val);
    }

    // ---------------------------------------------------------------------------
    //  Tests for extractPredicateInfo – AND / OR handling
    // ---------------------------------------------------------------------------

    /**
     * Build a mocked SqlBasicCall that looks like "tableAlias.field <op> literal".
     */
    private SqlBasicCall mockComparison(String tableAlias, String field, String literalValue, SqlKind opKind, String opName) {
        SqlIdentifier identifier = mock(SqlIdentifier.class);
        when(identifier.getKind()).thenReturn(SqlKind.IDENTIFIER);
        identifier.names = ImmutableList.copyOf(Lists.newArrayList(tableAlias, field));

        SqlNode literal = SqlLiteral.createCharString(literalValue, "UTF-8");

        SqlOperator operator = mock(SqlOperator.class);
        when(operator.getKind()).thenReturn(opKind);
        when(operator.getName()).thenReturn(opName);

        SqlBasicCall call = mock(SqlBasicCall.class);
        when(call.getKind()).thenReturn(opKind);
        when(call.getOperator()).thenReturn(operator);
        when(call.getOperands()).thenReturn(new SqlNode[]{identifier, literal});
        return call;
    }

    /** Build a mocked AND SqlBasicCall with the given operands. */
    private SqlBasicCall mockAnd(SqlNode... operands) {
        SqlOperator andOp = mock(SqlOperator.class);
        when(andOp.getKind()).thenReturn(SqlKind.AND);
        when(andOp.getName()).thenReturn("AND");

        SqlBasicCall andCall = mock(SqlBasicCall.class);
        when(andCall.getKind()).thenReturn(SqlKind.AND);
        when(andCall.getOperator()).thenReturn(andOp);
        when(andCall.getOperands()).thenReturn(operands);
        when(andCall.getOperandList()).thenReturn(Lists.newArrayList(operands));
        return andCall;
    }

    /** Build a mocked OR SqlBasicCall with the given operands. */
    private SqlBasicCall mockOr(SqlNode... operands) {
        SqlOperator orOp = mock(SqlOperator.class);
        when(orOp.getKind()).thenReturn(SqlKind.OR);
        when(orOp.getName()).thenReturn("OR");

        SqlBasicCall orCall = mock(SqlBasicCall.class);
        when(orCall.getKind()).thenReturn(SqlKind.OR);
        when(orCall.getOperator()).thenReturn(orOp);
        when(orCall.getOperands()).thenReturn(operands);
        return orCall;
    }

    private List<PredicateInfo> invokeExtractPredicateInfo(SqlNode whereNode) throws Exception {
        Method method = SidePredicatesParser.class.getDeclaredMethod("extractPredicateInfo", SqlNode.class, List.class);
        method.setAccessible(true);
        List<PredicateInfo> result = Lists.newArrayList();
        method.invoke(sidePredicatesParser, whereNode, result);
        return result;
    }

    @Test
    public void testExtractPredicateInfo_simpleAnd() throws Exception {
        // dim.status = 1 AND dim.type = 2
        SqlBasicCall eq1 = mockComparison("dim", "status", "1", SqlKind.EQUALS, "=");
        SqlBasicCall eq2 = mockComparison("dim", "type", "2", SqlKind.EQUALS, "=");
        SqlBasicCall andNode = mockAnd(eq1, eq2);

        List<PredicateInfo> predicates = invokeExtractPredicateInfo(andNode);

        Assert.assertEquals(2, predicates.size());
        Assert.assertEquals("status", predicates.get(0).getFieldName());
        Assert.assertEquals("type", predicates.get(1).getFieldName());
    }

    @Test
    public void testExtractPredicateInfo_orNodeSkipped() throws Exception {
        // dim.city = '杭州' OR dim.city = '上海'
        SqlBasicCall eq1 = mockComparison("dim", "city", "杭州", SqlKind.EQUALS, "=");
        SqlBasicCall eq2 = mockComparison("dim", "city", "上海", SqlKind.EQUALS, "=");
        SqlBasicCall orNode = mockOr(eq1, eq2);

        List<PredicateInfo> predicates = invokeExtractPredicateInfo(orNode);

        Assert.assertEquals(0, predicates.size());
    }

    /**
     * Core regression test for the reported bug:
     * (dim.city = '杭州' OR dim.city = '上海') AND dim.status = 1
     *
     * dim.status = 1 must appear in the extracted predicates even though the
     * left branch of the AND is an OR expression.
     */
    @Test
    public void testExtractPredicateInfo_orWithinAnd_safePredicateExtracted() throws Exception {
        SqlBasicCall eq1 = mockComparison("dim", "city", "杭州", SqlKind.EQUALS, "=");
        SqlBasicCall eq2 = mockComparison("dim", "city", "上海", SqlKind.EQUALS, "=");
        SqlBasicCall orNode = mockOr(eq1, eq2);
        SqlBasicCall eq3 = mockComparison("dim", "status", "1", SqlKind.EQUALS, "=");
        SqlBasicCall andNode = mockAnd(orNode, eq3);

        List<PredicateInfo> predicates = invokeExtractPredicateInfo(andNode);

        Assert.assertEquals(1, predicates.size());
        Assert.assertEquals("dim", predicates.get(0).getOwnerTable());
        Assert.assertEquals("status", predicates.get(0).getFieldName());
        Assert.assertEquals("1", predicates.get(0).getCondition());
        Assert.assertEquals("=", predicates.get(0).getOperatorName());
    }

    /**
     * Regression test for the flat-AND bug: when Calcite produces a single AND
     * node with 3+ operands (instead of a nested binary tree), all safe
     * predicates must still be extracted.
     *
     * (dim.city = '杭州' OR dim.city = '上海') AND dim.status = 1 AND dim.type = 3
     * represented as a flat AND with 3 operands.
     */
    @Test
    public void testExtractPredicateInfo_flatAndWithThreeOperands() throws Exception {
        SqlBasicCall eq1 = mockComparison("dim", "city", "杭州", SqlKind.EQUALS, "=");
        SqlBasicCall eq2 = mockComparison("dim", "city", "上海", SqlKind.EQUALS, "=");
        SqlBasicCall orNode = mockOr(eq1, eq2);
        SqlBasicCall eq3 = mockComparison("dim", "status", "1", SqlKind.EQUALS, "=");
        SqlBasicCall eq4 = mockComparison("dim", "type", "3", SqlKind.EQUALS, "=");
        // Flat AND with 3 operands (no nested binary AND tree)
        SqlBasicCall flatAnd = mockAnd(orNode, eq3, eq4);

        List<PredicateInfo> predicates = invokeExtractPredicateInfo(flatAnd);

        Assert.assertEquals(2, predicates.size());
        Assert.assertEquals("status", predicates.get(0).getFieldName());
        Assert.assertEquals("type", predicates.get(1).getFieldName());
    }

}
