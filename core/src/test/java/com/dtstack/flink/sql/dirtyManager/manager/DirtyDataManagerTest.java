package com.dtstack.flink.sql.dirtyManager.manager;

import com.alibaba.fastjson.JSONObject;
import com.dtstack.flink.sql.dirtyManager.consumer.AbstractDirtyDataConsumer;
import org.junit.Test;

import java.util.HashMap;
import java.util.Map;
import java.util.concurrent.TimeUnit;

import static org.junit.Assert.assertEquals;
import static org.junit.Assert.assertNotSame;

/**
 * Tests for DirtyDataManager instance isolation and lifecycle.
 */
public class DirtyDataManagerTest {

    private static class StubDirtyDataConsumer extends AbstractDirtyDataConsumer {
        private static final long serialVersionUID = 1L;

        @Override
        public void consume() throws InterruptedException {
            queue.poll(100, TimeUnit.MILLISECONDS);
        }

        @Override
        public void close() {
            isRunning.compareAndSet(true, false);
        }

        @Override
        public void init(Map<String, Object> properties) {
            // no-op
        }
    }

    /**
     * 连续两次 newInstance 返回独立实例，各自的计数器互不影响。
     */
    @Test
    public void testConsecutiveNewInstanceIsolation() {
        Map<String, Object> props = new HashMap<>();
        DirtyDataManager m1 = DirtyDataManager.newInstance(new StubDirtyDataConsumer(), props);
        DirtyDataManager m2 = DirtyDataManager.newInstance(new StubDirtyDataConsumer(), props);

        assertNotSame(m1, m2);

        m1.execute();
        m1.collectDirtyData("bad1", "err1");
        m1.collectDirtyData("bad2", "err2");

        assertEquals(2, m1.getCount().get());
        assertEquals(0, m1.getErrorCount().get());

        // m2 untouched
        assertEquals(0, m2.getCount().get());
        assertEquals(0, m2.getErrorCount().get());

        m1.close();
    }

    /**
     * close 一个 manager 后，新建的 manager 拥有全新的状态，不受前一个影响。
     */
    @Test
    public void testCloseAndNewInstance() {
        Map<String, Object> props = new HashMap<>();

        DirtyDataManager m1 = DirtyDataManager.newInstance(new StubDirtyDataConsumer(), props);
        m1.execute();
        m1.collectDirtyData("bad1", "err1");
        assertEquals(1, m1.getCount().get());
        m1.close();

        DirtyDataManager m2 = DirtyDataManager.newInstance(new StubDirtyDataConsumer(), props);
        m2.execute();
        m2.collectDirtyData("bad2", "err2");

        assertEquals(1, m2.getCount().get());
        assertEquals(0, m2.getErrorCount().get());
        m2.close();
    }

    /**
     * buildDefaultDirty 返回 type=console、printLimit=1000 的默认配置。
     */
    @Test
    public void testBuildDefaultDirty() {
        String dirtyStr = DirtyDataManager.buildDefaultDirty();
        JSONObject json = JSONObject.parseObject(dirtyStr);

        assertEquals("console", json.getString("type"));
        assertEquals("1000", json.getString("printLimit"));
    }
}
