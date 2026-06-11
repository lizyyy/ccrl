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
import org.junit.Test;

import java.util.HashMap;
import java.util.Map;

import static org.junit.Assert.assertEquals;
import static org.junit.Assert.assertTrue;

public class SampleCalculateHelperTest {

    private static final String TOPIC = "test-topic";

    // ---------------------------------------------------------------
    // Helper utilities
    // ---------------------------------------------------------------

    private KafkaTopicPartition partition(int id) {
        return new KafkaTopicPartition(TOPIC, id);
    }

    private OffsetMap buildOffsetMap(Map<KafkaTopicPartition, Long> earliest,
                                     Map<KafkaTopicPartition, Long> latest) {
        OffsetMap offsetMap = new OffsetMap();
        offsetMap.setEarliest(earliest);
        offsetMap.setLatest(latest);
        return offsetMap;
    }

    /** Build assigned-partitions map with a dummy initial offset (unused by the logic). */
    private Map<KafkaTopicPartition, Long> assignedPartitions(KafkaTopicPartition... partitions) {
        Map<KafkaTopicPartition, Long> assigned = new HashMap<>();
        for (KafkaTopicPartition p : partitions) {
            assigned.put(p, 0L);
        }
        return assigned;
    }

    /**
     * Back-calculate the sample size actually assigned to a partition from the reset offset.
     *
     * <p>The production code sets:
     * <ul>
     *   <li>resetOffset = latest - sample - 1  when difference >= sample</li>
     *   <li>resetOffset = earliest - 1         when difference < sample (consume all)</li>
     * </ul>
     */
    private long actualSample(KafkaTopicPartition p, long resetOffset,
                              Map<KafkaTopicPartition, Long> earliest,
                              Map<KafkaTopicPartition, Long> latest) {
        if (resetOffset == earliest.get(p) - 1) {
            // Consumes everything available
            return latest.get(p) - earliest.get(p);
        }
        return latest.get(p) - resetOffset - 1;
    }

    // ---------------------------------------------------------------
    // 1. Small sample: sampleSize < partitionCount
    // ---------------------------------------------------------------

    @Test
    public void testSmallSample_distributesOnePerPartition() {
        // 5 partitions, sampleSize=3 → 3 partitions get 1, 2 get 0
        KafkaTopicPartition p0 = partition(0), p1 = partition(1), p2 = partition(2),
                p3 = partition(3), p4 = partition(4);

        Map<KafkaTopicPartition, Long> earliest = new HashMap<>();
        Map<KafkaTopicPartition, Long> latest = new HashMap<>();
        for (KafkaTopicPartition p : new KafkaTopicPartition[]{p0, p1, p2, p3, p4}) {
            earliest.put(p, 0L);
            latest.put(p, 100L); // difference=100, plenty of data
        }

        OffsetMap offsetMap = buildOffsetMap(earliest, latest);
        Map<KafkaTopicPartition, Long> assigned = assignedPartitions(p0, p1, p2, p3, p4);

        Map<KafkaTopicPartition, Long> result =
                SampleCalculateHelper.rebuildAssignedPartitionsWithInitialOffsets(
                        offsetMap, 3L, assigned);

        long total = 0;
        for (KafkaTopicPartition p : assigned.keySet()) {
            long s = actualSample(p, result.get(p), earliest, latest);
            assertTrue("Each partition should get at most 1", s <= 1);
            total += s;
        }
        assertEquals("Total distributed should equal sampleSize", 3L, total);
    }

    // ---------------------------------------------------------------
    // 2. Large sample with remainder (sampleSize > partitionCount)
    // ---------------------------------------------------------------

    @Test
    public void testLargeSample_remainderDistributed() {
        // 3 partitions, sampleSize=10 → base=3, remainder=1
        // Expected: one partition gets 4, two get 3 → total=10
        KafkaTopicPartition p0 = partition(0), p1 = partition(1), p2 = partition(2);

        Map<KafkaTopicPartition, Long> earliest = new HashMap<>();
        Map<KafkaTopicPartition, Long> latest = new HashMap<>();
        for (KafkaTopicPartition p : new KafkaTopicPartition[]{p0, p1, p2}) {
            earliest.put(p, 0L);
            latest.put(p, 100L);
        }

        OffsetMap offsetMap = buildOffsetMap(earliest, latest);
        Map<KafkaTopicPartition, Long> assigned = assignedPartitions(p0, p1, p2);

        Map<KafkaTopicPartition, Long> result =
                SampleCalculateHelper.rebuildAssignedPartitionsWithInitialOffsets(
                        offsetMap, 10L, assigned);

        long total = 0;
        for (KafkaTopicPartition p : assigned.keySet()) {
            total += actualSample(p, result.get(p), earliest, latest);
        }
        assertEquals("Remainder must not be dropped", 10L, total);
    }

    @Test
    public void testLargeSample_remainderTwo() {
        // 3 partitions, sampleSize=11 → base=3, remainder=2
        // Expected: two partitions get 4, one gets 3 → total=11
        KafkaTopicPartition p0 = partition(0), p1 = partition(1), p2 = partition(2);

        Map<KafkaTopicPartition, Long> earliest = new HashMap<>();
        Map<KafkaTopicPartition, Long> latest = new HashMap<>();
        for (KafkaTopicPartition p : new KafkaTopicPartition[]{p0, p1, p2}) {
            earliest.put(p, 0L);
            latest.put(p, 100L);
        }

        OffsetMap offsetMap = buildOffsetMap(earliest, latest);
        Map<KafkaTopicPartition, Long> assigned = assignedPartitions(p0, p1, p2);

        Map<KafkaTopicPartition, Long> result =
                SampleCalculateHelper.rebuildAssignedPartitionsWithInitialOffsets(
                        offsetMap, 11L, assigned);

        long total = 0;
        for (KafkaTopicPartition p : assigned.keySet()) {
            total += actualSample(p, result.get(p), earliest, latest);
        }
        assertEquals("Remainder of 2 must be distributed", 11L, total);
    }

    // ---------------------------------------------------------------
    // 3. Empty partitions (difference = 0)
    // ---------------------------------------------------------------

    @Test
    public void testAllPartitionsEmpty() {
        // 3 partitions all empty, sampleSize=5 → all get 0
        KafkaTopicPartition p0 = partition(0), p1 = partition(1), p2 = partition(2);

        Map<KafkaTopicPartition, Long> earliest = new HashMap<>();
        Map<KafkaTopicPartition, Long> latest = new HashMap<>();
        for (KafkaTopicPartition p : new KafkaTopicPartition[]{p0, p1, p2}) {
            earliest.put(p, 50L);
            latest.put(p, 50L); // difference=0
        }

        OffsetMap offsetMap = buildOffsetMap(earliest, latest);
        Map<KafkaTopicPartition, Long> assigned = assignedPartitions(p0, p1, p2);

        Map<KafkaTopicPartition, Long> result =
                SampleCalculateHelper.rebuildAssignedPartitionsWithInitialOffsets(
                        offsetMap, 5L, assigned);

        long total = 0;
        for (KafkaTopicPartition p : assigned.keySet()) {
            total += actualSample(p, result.get(p), earliest, latest);
        }
        assertEquals("Empty partitions should yield 0 total", 0L, total);
    }

    @Test
    public void testSomePartitionsEmpty_largeSample() {
        // 3 partitions, sampleSize=10, p2 is empty
        // base=3, remainder=1 → p0 gets 4, p1 gets 3, p2 gets 0 (empty)
        // But p2 can only take 0 → remainder redistributed to p0/p1
        KafkaTopicPartition p0 = partition(0), p1 = partition(1), p2 = partition(2);

        Map<KafkaTopicPartition, Long> earliest = new HashMap<>();
        Map<KafkaTopicPartition, Long> latest = new HashMap<>();
        earliest.put(p0, 0L);  latest.put(p0, 100L); // diff=100
        earliest.put(p1, 0L);  latest.put(p1, 100L); // diff=100
        earliest.put(p2, 50L); latest.put(p2, 50L);  // diff=0

        OffsetMap offsetMap = buildOffsetMap(earliest, latest);
        Map<KafkaTopicPartition, Long> assigned = assignedPartitions(p0, p1, p2);

        Map<KafkaTopicPartition, Long> result =
                SampleCalculateHelper.rebuildAssignedPartitionsWithInitialOffsets(
                        offsetMap, 10L, assigned);

        long total = 0;
        for (KafkaTopicPartition p : assigned.keySet()) {
            total += actualSample(p, result.get(p), earliest, latest);
        }
        assertEquals("Remainder should go to non-empty partitions", 10L, total);
    }

    @Test
    public void testSomePartitionsEmpty_smallSample() {
        // 4 partitions, sampleSize=2, p0 and p1 are empty
        // eachSampleSize=0, remainder=2 → distribute to p2, p3
        KafkaTopicPartition p0 = partition(0), p1 = partition(1),
                p2 = partition(2), p3 = partition(3);

        Map<KafkaTopicPartition, Long> earliest = new HashMap<>();
        Map<KafkaTopicPartition, Long> latest = new HashMap<>();
        earliest.put(p0, 10L); latest.put(p0, 10L); // diff=0
        earliest.put(p1, 20L); latest.put(p1, 20L); // diff=0
        earliest.put(p2, 0L);  latest.put(p2, 100L); // diff=100
        earliest.put(p3, 0L);  latest.put(p3, 100L); // diff=100

        OffsetMap offsetMap = buildOffsetMap(earliest, latest);
        Map<KafkaTopicPartition, Long> assigned = assignedPartitions(p0, p1, p2, p3);

        Map<KafkaTopicPartition, Long> result =
                SampleCalculateHelper.rebuildAssignedPartitionsWithInitialOffsets(
                        offsetMap, 2L, assigned);

        long total = 0;
        for (KafkaTopicPartition p : assigned.keySet()) {
            total += actualSample(p, result.get(p), earliest, latest);
        }
        assertEquals("Sample should go to non-empty partitions", 2L, total);
    }

    // ---------------------------------------------------------------
    // 4. Remainder capped by partition capacity
    // ---------------------------------------------------------------

    @Test
    public void testRemainderCappedByPartitionCapacity() {
        // 3 partitions, sampleSize=10
        // p0: diff=2 (small), p1: diff=100, p2: diff=100
        // base=3, p0 capped at 2 → shortfall + remainder redistributed to p1/p2
        // Expected total = 10 (2 + 4 + 4 or similar)
        KafkaTopicPartition p0 = partition(0), p1 = partition(1), p2 = partition(2);

        Map<KafkaTopicPartition, Long> earliest = new HashMap<>();
        Map<KafkaTopicPartition, Long> latest = new HashMap<>();
        earliest.put(p0, 0L);  latest.put(p0, 2L);   // diff=2
        earliest.put(p1, 0L);  latest.put(p1, 100L);  // diff=100
        earliest.put(p2, 0L);  latest.put(p2, 100L);  // diff=100

        OffsetMap offsetMap = buildOffsetMap(earliest, latest);
        Map<KafkaTopicPartition, Long> assigned = assignedPartitions(p0, p1, p2);

        Map<KafkaTopicPartition, Long> result =
                SampleCalculateHelper.rebuildAssignedPartitionsWithInitialOffsets(
                        offsetMap, 10L, assigned);

        long total = 0;
        for (KafkaTopicPartition p : assigned.keySet()) {
            total += actualSample(p, result.get(p), earliest, latest);
        }
        // After redistribution, total should equal sampleSize
        assertEquals("Should distribute as much as possible up to sampleSize", 10L, total);
    }

    // ---------------------------------------------------------------
    // 5. Exact division: no remainder
    // ---------------------------------------------------------------

    @Test
    public void testExactDivision() {
        // 3 partitions, sampleSize=9 → each gets 3, no remainder
        KafkaTopicPartition p0 = partition(0), p1 = partition(1), p2 = partition(2);

        Map<KafkaTopicPartition, Long> earliest = new HashMap<>();
        Map<KafkaTopicPartition, Long> latest = new HashMap<>();
        for (KafkaTopicPartition p : new KafkaTopicPartition[]{p0, p1, p2}) {
            earliest.put(p, 0L);
            latest.put(p, 100L);
        }

        OffsetMap offsetMap = buildOffsetMap(earliest, latest);
        Map<KafkaTopicPartition, Long> assigned = assignedPartitions(p0, p1, p2);

        Map<KafkaTopicPartition, Long> result =
                SampleCalculateHelper.rebuildAssignedPartitionsWithInitialOffsets(
                        offsetMap, 9L, assigned);

        long total = 0;
        for (KafkaTopicPartition p : assigned.keySet()) {
            long s = actualSample(p, result.get(p), earliest, latest);
            assertEquals("Each partition should get exactly 3", 3L, s);
            total += s;
        }
        assertEquals(9L, total);
    }

    // ---------------------------------------------------------------
    // 6. Single partition
    // ---------------------------------------------------------------

    @Test
    public void testSinglePartition() {
        KafkaTopicPartition p0 = partition(0);

        Map<KafkaTopicPartition, Long> earliest = new HashMap<>();
        Map<KafkaTopicPartition, Long> latest = new HashMap<>();
        earliest.put(p0, 0L);
        latest.put(p0, 10L);

        OffsetMap offsetMap = buildOffsetMap(earliest, latest);
        Map<KafkaTopicPartition, Long> assigned = assignedPartitions(p0);

        Map<KafkaTopicPartition, Long> result =
                SampleCalculateHelper.rebuildAssignedPartitionsWithInitialOffsets(
                        offsetMap, 5L, assigned);

        long s = actualSample(p0, result.get(p0), earliest, latest);
        assertEquals(5L, s);
    }

    @Test
    public void testSinglePartition_sampleExceedsData() {
        KafkaTopicPartition p0 = partition(0);

        Map<KafkaTopicPartition, Long> earliest = new HashMap<>();
        Map<KafkaTopicPartition, Long> latest = new HashMap<>();
        earliest.put(p0, 0L);
        latest.put(p0, 3L); // only 3 messages available

        OffsetMap offsetMap = buildOffsetMap(earliest, latest);
        Map<KafkaTopicPartition, Long> assigned = assignedPartitions(p0);

        Map<KafkaTopicPartition, Long> result =
                SampleCalculateHelper.rebuildAssignedPartitionsWithInitialOffsets(
                        offsetMap, 5L, assigned);

        long s = actualSample(p0, result.get(p0), earliest, latest);
        assertEquals("Should consume all available data", 3L, s);
    }
}
