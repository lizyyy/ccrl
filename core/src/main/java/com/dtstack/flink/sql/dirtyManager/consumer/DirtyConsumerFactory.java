/*
 * Licensed to the Apache Software Foundation (ASF) under one
 * or more contributor license agreements.  See the NOTICE file
 * distributed with this work for additional information
 * regarding copyright ownership.  The ASF licenses this file
 * to you under the Apache License, Version 2.0 (the
 * "License"); you may not use this file except in compliance
 * with the License.  You may obtain a copy of the License at
 *
 *     http://www.apache.org/licenses/LICENSE-2.0
 *
 * Unless required by applicable law or agreed to in writing, software
 * distributed under the License is distributed on an "AS IS" BASIS,
 * WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
 * See the License for the specific language governing permissions and
 * limitations under the License.
 */

package com.dtstack.flink.sql.dirtyManager.consumer;

import com.dtstack.flink.sql.classloader.ClassLoaderManager;
import com.dtstack.flink.sql.util.PluginUtil;
import org.slf4j.Logger;
import org.slf4j.LoggerFactory;

import java.io.File;
import java.lang.reflect.Constructor;
import java.util.Objects;

import static com.dtstack.flink.sql.util.PluginUtil.upperCaseFirstChar;

/**
 * @author tiezhu
 * Company dtstack
 * Date 2020/12/21 星期一
 */
public class DirtyConsumerFactory {
    private static final Logger LOG = LoggerFactory.getLogger(DirtyConsumerFactory.class);

    public static final String DEFAULT_DIRTY_TYPE = "console";
    public static final String DIRTY_CONSUMER_PATH = "dirtyData";
    public static final String CLASS_PRE_STR = "com.dtstack.flink.sql.dirty";
    public static final String CLASS_POST_STR = "DirtyDataConsumer";

    /**
     * 通过动态方式去加载脏数据插件
     *
     * @param dirtyType      脏数据插件类型
     * @param pluginPath     脏数据插件直地址
     * @param pluginLoadMode 插件加载方式
     * @return 脏数据消费者
     * @throws Exception exception
     */
    public static AbstractDirtyDataConsumer getDirtyConsumer(
            String dirtyType
            , String pluginPath
            , String pluginLoadMode) throws Exception {
        if (Objects.isNull(dirtyType)) {
            dirtyType = DEFAULT_DIRTY_TYPE;
        }
        String className = CLASS_PRE_STR + "." + dirtyType.toLowerCase() + "." + upperCaseFirstChar(dirtyType + CLASS_POST_STR);

        // When pluginPath is null/empty (e.g. default console without explicit dirtyProperties),
        // try to load the consumer class directly from the current classloader.
        // This allows the default console consumer to work without an external plugin JAR.
        if (pluginPath == null || pluginPath.isEmpty() || "null".equals(pluginPath)) {
            return loadFromClasspath(className);
        }

        String consumerType = DIRTY_CONSUMER_PATH + File.separator + dirtyType;
        String consumerJar = PluginUtil.getJarFileDirPath(consumerType, pluginPath, pluginLoadMode);
        return ClassLoaderManager.newInstance(consumerJar, cl -> {
            Class<?> clazz = cl.loadClass(className);
            Constructor<?> constructor = clazz.getConstructor();
            return (AbstractDirtyDataConsumer) constructor.newInstance();
        });
    }

    /**
     * Load the dirty data consumer from the current classloader (classpath fallback).
     * Used when no external plugin path is configured, e.g. the default console consumer.
     *
     * @param className fully qualified class name
     * @return dirty data consumer instance
     * @throws Exception if the class cannot be loaded or instantiated
     */
    private static AbstractDirtyDataConsumer loadFromClasspath(String className) throws Exception {
        LOG.info("Loading dirty data consumer from classpath: {}", className);
        Class<?> clazz = Class.forName(className);
        Constructor<?> constructor = clazz.getConstructor();
        return (AbstractDirtyDataConsumer) constructor.newInstance();
    }
}
