package io.hypersistence.utils.jdbc.validator;

import net.ttddyy.dsproxy.QueryCount;
import net.ttddyy.dsproxy.QueryCountHolder;
import org.junit.After;
import org.junit.Before;
import org.junit.Test;

import static org.junit.Assert.*;

public class SQLStatementCountValidatorTest {

    @Before
    public void setUp() {
        QueryCountHolder.clear();
        QueryCount queryCount = new QueryCount();
        queryCount.setSelect(5);
        queryCount.setInsert(3);
        queryCount.setUpdate(2);
        queryCount.setDelete(1);
        queryCount.setTotal(11);
        QueryCountHolder.put("test", queryCount);
    }

    @After
    public void tearDown() {
        QueryCountHolder.clear();
    }

    @Test
    public void testSelectCountMismatchIncludesAllCounts() {
        try {
            SQLStatementCountValidator.assertSelectCount(1);
            fail("Expected SQLStatementCountMismatchException");
        } catch (SQLStatementCountMismatchException e) {
            assertEquals(1, e.getExpected());
            assertEquals(5, e.getRecorded());
            assertTrue(
                e.getMessage().contains("Expected [1] SELECT statement but recorded [5] instead!")
            );
            assertTrue(
                e.getMessage().contains("select=5")
            );
            assertTrue(
                e.getMessage().contains("insert=3")
            );
            assertTrue(
                e.getMessage().contains("update=2")
            );
            assertTrue(
                e.getMessage().contains("delete=1")
            );
            assertTrue(
                e.getMessage().contains("total=11")
            );
        }
    }

    @Test
    public void testInsertCountMismatchIncludesAllCounts() {
        try {
            SQLStatementCountValidator.assertInsertCount(0);
            fail("Expected SQLStatementCountMismatchException");
        } catch (SQLStatementCountMismatchException e) {
            assertEquals(0, e.getExpected());
            assertEquals(3, e.getRecorded());
            assertTrue(
                e.getMessage().contains("Expected [0] INSERT statement but recorded [3] instead!")
            );
            assertTrue(
                e.getMessage().contains("select=5")
            );
            assertTrue(
                e.getMessage().contains("insert=3")
            );
        }
    }

    @Test
    public void testUpdateCountMismatchIncludesAllCounts() {
        try {
            SQLStatementCountValidator.assertUpdateCount(0);
            fail("Expected SQLStatementCountMismatchException");
        } catch (SQLStatementCountMismatchException e) {
            assertEquals(0, e.getExpected());
            assertEquals(2, e.getRecorded());
            assertTrue(
                e.getMessage().contains("Expected [0] UPDATE statement but recorded [2] instead!")
            );
            assertTrue(
                e.getMessage().contains("update=2")
            );
        }
    }

    @Test
    public void testDeleteCountMismatchIncludesAllCounts() {
        try {
            SQLStatementCountValidator.assertDeleteCount(0);
            fail("Expected SQLStatementCountMismatchException");
        } catch (SQLStatementCountMismatchException e) {
            assertEquals(0, e.getExpected());
            assertEquals(1, e.getRecorded());
            assertTrue(
                e.getMessage().contains("Expected [0] DELETE statement but recorded [1] instead!")
            );
            assertTrue(
                e.getMessage().contains("delete=1")
            );
        }
    }

    @Test
    public void testTotalCountMismatchIncludesAllCounts() {
        try {
            SQLStatementCountValidator.assertTotalCount(0);
            fail("Expected SQLStatementCountMismatchException");
        } catch (SQLStatementCountMismatchException e) {
            assertEquals(0, e.getExpected());
            assertEquals(11, e.getRecorded());
            assertTrue(
                e.getMessage().contains("Expected a total of [0] statement(s) but recorded [11] instead!")
            );
            assertTrue(
                e.getMessage().contains("select=5")
            );
            assertTrue(
                e.getMessage().contains("insert=3")
            );
            assertTrue(
                e.getMessage().contains("update=2")
            );
            assertTrue(
                e.getMessage().contains("delete=1")
            );
            assertTrue(
                e.getMessage().contains("total=11")
            );
        }
    }

    @Test
    public void testMatchingCountDoesNotThrow() {
        SQLStatementCountValidator.assertSelectCount(5);
        SQLStatementCountValidator.assertInsertCount(3);
        SQLStatementCountValidator.assertUpdateCount(2);
        SQLStatementCountValidator.assertDeleteCount(1);
        SQLStatementCountValidator.assertTotalCount(11);
    }
}
