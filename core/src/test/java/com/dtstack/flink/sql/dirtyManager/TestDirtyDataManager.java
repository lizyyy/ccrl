/*
 * Licensed to the Apache Software Foundation (ASF) under one
 * or more contributor license agreements.  See the NOTICE file
 * distributed with this work for additional information
 * regarding copyright ownership.  The ASF licenses this file
 * to you under the Apache License, Version 2.0 (the
 * "License"); you may not use this file except in compliance
 * with the License.  You may obtain a copy of the License at
 *
 * http://www.apache.org/licenses/LICENSE-2.0
 *
 * Unless required by applicable law or agreed to in writing, software
 * distributed under the License is distributed on an "AS IS" BASIS,
 * WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
 * See the License for the specific language governing permissions and
 * limitations under the License.
 */

package com.dtstack.flink.sql.dirtyManager;

import com.alibaba.fastjson.JSONObject;
import com.dtstack.flink.sql.dirtyManager.consumer.AbstractDirtyDataConsumer;
import com.dtstack.flink.sql.dirtyManager.consumer.DirtyConsumerFactory;
import com.dtstack.flink.sql.dirtyManager.manager.DirtyDataManager;
import org.junit.Before;
import org.junit.Test;
import org.junit.runner.RunWith;
import org.powermock.api.mockito.PowerMockito;
import org.powermock.core.classloader.annotations.PrepareForTest;
import org.powermock.modules.junit4.PowerMockRunner;

import java.util.HashMap;
import java.util.Map;
import java.util.concurrent.atomic.AtomicBoolean;

import static org.junit.Assert.assertEquals;
import static org.junit.Assert.assertNotNull;
import static org.junit.Assert.assertTrue;
import static org.mockito.ArgumentMatchers.anyString;
import static org.mockito.Mockito.mock;
import static org.mockito.Mockito.when;

/**
 * DirtyDataManager 状态隔离测试：
 * 覆盖连续初始化、close 后再启动、默认 console 配置场景。
 */
@RunWith(PowerMockRunner.class)
@PrepareForTest({DirtyConsumerFactory.class})
public class TestDirtyDataManager {

    private AbstractDirtyDataConsumer mockConsumer;

    @Before
    public void setUp() throws Exception {
        mockConsumer = mock(AbstractDirtyDataConsumer.class);
        when(mockConsumer.isRunning()).thenReturn(true);
        // 使 consumer 内部 isRunning 为 true，避免 newInstance 内部 close 触发 NPE
        mockConsumer.isRunning = new AtomicBoolean(true);

        PowerMockito.mockStatic(DirtyConsumerFactory.class);
        PowerMockito.when(DirtyConsumerFactory.getDirtyConsumer(
                anyString(), anyString(), anyString())).thenReturn(mockConsumer);
    }

    private Map<String, Object> newConsoleProps() {
        Map<String, Object> props = new HashMap<>();
        props.put("type", "console");
        return props;
    }

    /**
     * 连续两次 newInstance，第二次应将计数器重置为 0，不携带上一轮状态
     */
    @Test
    public void testConsecutiveInit_resetsCounters() {
        Map<String, Object> props = newConsoleProps();

        DirtyDataManager first = DirtyDataManager.newInstance(props);
        first.getCount().incrementAndGet();
        first.getErrorCount().incrementAndGet();

        DirtyDataManager second = DirtyDataManager.newInstance(props);

        assertEquals("count 应在第二次初始化后重置", 0L, second.getCount().get());
        assertEquals("errorCount 应在第二次初始化后重置", 0L, second.getErrorCount().get());
    }

    /**
     * close 后再 newInstance，计数器应从零开始，consumer 应为全新状态
     */
    @Test
    public void testCloseThenRestart_freshState() {
        Map<String, Object> props = newConsoleProps();

        DirtyDataManager manager = DirtyDataManager.newInstance(props);
        manager.getCount().set(100);
        manager.getErrorCount().set(10);
        manager.close();

        // 重置 mock consumer 的运行状态，模拟新一轮启动
        when(mockConsumer.isRunning()).thenReturn(true);
        mockConsumer.isRunning = new AtomicBoolean(true);

        DirtyDataManager restarted = DirtyDataManager.newInstance(props);

        assertEquals("重启后 count 应为 0", 0L, restarted.getCount().get());
        assertEquals("重启后 errorCount 应为 0", 0L, restarted.getErrorCount().get());
    }

    /**
     * buildDefaultDirty 应返回 type=console、printLimit=1000 的 JSON 配置
     */
    @Test
    public void testBuildDefaultDirty_consoleConfig() {
        String defaultDirty = DirtyDataManager.buildDefaultDirty();
        JSONObject json = JSONObject.parseObject(defaultDirty);

        assertEquals("console", json.getString("type"));
        assertEquals("1000", json.getString("printLimit"));
    }

    /**
     * close 后再次调用 execute，应能重新创建线程池而不抛出异常
     */
    @Test
    public void testExecuteCreatesNewPoolAfterClose() {
        Map<String, Object> props = newConsoleProps();
        DirtyDataManager manager = DirtyDataManager.newInstance(props);

        manager.execute();
        manager.close();

        // 重置 consumer 状态，使 isRunning 为 true，模拟新一轮
        when(mockConsumer.isRunning()).thenReturn(true);
        mockConsumer.isRunning = new AtomicBoolean(true);

        // 再次 execute 不应抛出异常（内部重新创建线程池）
        manager.execute();
        manager.close();
    }

    /**
     * 连续初始化时，配置参数（blockingInterval、errorLimitRate）应按新配置覆盖旧值
     */
    @Test
    public void testConsecutiveInit_overridesConfig() {
        Map<String, Object> props1 = newConsoleProps();
        props1.put("blockingInterval", "30");
        props1.put("errorLimitRate", "0.5");

        DirtyDataManager first = DirtyDataManager.newInstance(props1);
        assertEquals(30L, first.getBlockingInterval());
        assertEquals(0.5, first.getErrorLimitRate(), 0.001);

        Map<String, Object> props2 = newConsoleProps();
        props2.put("blockingInterval", "120");
        props2.put("errorLimitRate", "0.9");

        DirtyDataManager second = DirtyDataManager.newInstance(props2);
        assertEquals(120L, second.getBlockingInterval());
        assertEquals(0.9, second.getErrorLimitRate(), 0.001);
    }

    /**
     * newInstance 返回值不为 null，且始终是同一单例引用
     */
    @Test
    public void testNewInstance_returnsSameSingleton() {
        Map<String, Object> props = newConsoleProps();
        DirtyDataManager first = DirtyDataManager.newInstance(props);
        DirtyDataManager second = DirtyDataManager.newInstance(props);

        assertNotNull(first);
        assertTrue("两次 newInstance 应返回同一实例", first == second);
    }
}
