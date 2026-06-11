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

package com.dtstack.flink.sql.source.kafka.sample;

import org.apache.flink.streaming.connectors.kafka.internals.KafkaTopicPartition;

import java.util.ArrayList;
import java.util.Comparator;
import java.util.HashMap;
import java.util.List;
import java.util.Map;

/**
 * Date: 2021/05/25 Company: www.dtstack.com
 *
 * @author tiezhu
 */
public class SampleCalculateHelper {

    /** 根据获取的 begin-offset 和 end-offset 来重新规划 */
    public static Map<KafkaTopicPartition, Long> rebuildAssignedPartitionsWithInitialOffsets(
            OffsetMap offsetMap,
            Long sampleSize,
            Map<KafkaTopicPartition, Long> assignedPartitionsWithInitialOffsets) {

        Map<KafkaTopicPartition, Long> latest = offsetMap.getLatest();
        Map<KafkaTopicPartition, Long> earliest = offsetMap.getEarliest();
        Map<KafkaTopicPartition, Long> resetOffsets = new HashMap<>();

        Map<KafkaTopicPartition, Long> sampleOfEachPartition =
                calculateSampleSizeOfEachPartition(sampleSize, offsetMap);

        for (KafkaTopicPartition partition : assignedPartitionsWithInitialOffsets.keySet()) {
            Long earliestOffset = earliest.get(partition);
            Long latestOffset = latest.get(partition);
            // 判断当前kafka 可消费数是否满足 样本大小sampleSize
            Long sampleOfCurrentPartition = sampleOfEachPartition.get(partition);

            if (offsetMap.getDifference(partition) >= sampleOfCurrentPartition) {
                resetOffsets.put(partition, latestOffset - sampleOfCurrentPartition - 1);
            } else {
                resetOffsets.put(partition, earliestOffset - 1);
            }
        }

        return resetOffsets;
    }

    /**
     * Calculate the sample size of each partition. The total sample size is distributed across
     * partitions as evenly as possible. Remainders are assigned one-by-one to partitions that still
     * have consumable data (sorted by topic and partition number for stability). Each partition's
     * allocation is capped at its available message count (latest - earliest).
     *
     * @param sampleSize total sample size to distribute
     * @param offsetMap offset map containing earliest/latest offsets per partition
     * @return the map of partition to its allocated sample size
     */
    static Map<KafkaTopicPartition, Long> calculateSampleSizeOfEachPartition(
            Long sampleSize, OffsetMap offsetMap) {
        Map<KafkaTopicPartition, Long> result = new HashMap<>();
        Map<KafkaTopicPartition, Long> latest = offsetMap.getLatest();

        // 按 topic + partition 排序，保证余数分配的稳定性
        List<KafkaTopicPartition> sortedPartitions = new ArrayList<>(latest.keySet());
        sortedPartitions.sort(
                Comparator.comparing(KafkaTopicPartition::getTopic)
                        .thenComparingInt(KafkaTopicPartition::getPartition));

        for (KafkaTopicPartition p : sortedPartitions) {
            result.put(p, 0L);
        }

        long remaining = sampleSize;

        while (remaining > 0) {
            // 找出还有剩余容量的分区
            List<KafkaTopicPartition> eligible = new ArrayList<>();
            for (KafkaTopicPartition p : sortedPartitions) {
                long capacity = offsetMap.getDifference(p);
                if (result.get(p) < capacity) {
                    eligible.add(p);
                }
            }

            if (eligible.isEmpty()) {
                break;
            }

            long share = remaining / eligible.size();
            long extra = remaining % eligible.size();

            for (int i = 0; i < eligible.size() && remaining > 0; i++) {
                KafkaTopicPartition p = eligible.get(i);
                long capacity = offsetMap.getDifference(p);
                long allocated = result.get(p);
                long toAdd = share + (i < extra ? 1 : 0);
                toAdd = Math.min(toAdd, capacity - allocated);
                result.put(p, allocated + toAdd);
                remaining -= toAdd;
            }
        }

        return result;
    }
}
