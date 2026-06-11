package com.dtstack.flink.sql.source.kafka.sample;

import org.apache.flink.streaming.connectors.kafka.internals.KafkaTopicPartition;

import org.junit.Test;

import java.util.HashMap;
import java.util.Map;

import static org.junit.Assert.assertEquals;

public class SampleCalculateHelperTest {

    private static final String TOPIC = "test-topic";

    // ======================== calculateSampleSizeOfEachPartition ========================

    @Test
    public void testEvenDistribution() {
        OffsetMap offsetMap = buildOffsetMap(100, 100, 100);

        Map<KafkaTopicPartition, Long> result =
                SampleCalculateHelper.calculateSampleSizeOfEachPartition(9L, offsetMap);

        assertPartitionSample(result, 0, 3L);
        assertPartitionSample(result, 1, 3L);
        assertPartitionSample(result, 2, 3L);
        assertTotalEquals(9L, result);
    }

    @Test
    public void testRemainderDistribution() {
        OffsetMap offsetMap = buildOffsetMap(100, 100, 100);

        Map<KafkaTopicPartition, Long> result =
                SampleCalculateHelper.calculateSampleSizeOfEachPartition(10L, offsetMap);

        // 余数 1 应分配给排序最前的分区(partition-0)
        assertPartitionSample(result, 0, 4L);
        assertPartitionSample(result, 1, 3L);
        assertPartitionSample(result, 2, 3L);
        assertTotalEquals(10L, result);
    }

    @Test
    public void testRemainderTwo() {
        OffsetMap offsetMap = buildOffsetMap(100, 100, 100);

        Map<KafkaTopicPartition, Long> result =
                SampleCalculateHelper.calculateSampleSizeOfEachPartition(11L, offsetMap);

        // 余数 2 应分配给 partition-0 和 partition-1
        assertPartitionSample(result, 0, 4L);
        assertPartitionSample(result, 1, 4L);
        assertPartitionSample(result, 2, 3L);
        assertTotalEquals(11L, result);
    }

    @Test
    public void testSmallSampleSize() {
        OffsetMap offsetMap = buildOffsetMap(100, 100, 100);

        Map<KafkaTopicPartition, Long> result =
                SampleCalculateHelper.calculateSampleSizeOfEachPartition(2L, offsetMap);

        assertPartitionSample(result, 0, 1L);
        assertPartitionSample(result, 1, 1L);
        assertPartitionSample(result, 2, 0L);
        assertTotalEquals(2L, result);
    }

    @Test
    public void testSmallSampleSizeOne() {
        OffsetMap offsetMap = buildOffsetMap(100, 100, 100);

        Map<KafkaTopicPartition, Long> result =
                SampleCalculateHelper.calculateSampleSizeOfEachPartition(1L, offsetMap);

        assertPartitionSample(result, 0, 1L);
        assertPartitionSample(result, 1, 0L);
        assertPartitionSample(result, 2, 0L);
        assertTotalEquals(1L, result);
    }

    @Test
    public void testEmptyPartitionsSkipped() {
        // partition-0 为空，partition-1 和 partition-2 各有 100 条
        OffsetMap offsetMap = buildOffsetMap(0, 100, 100);

        Map<KafkaTopicPartition, Long> result =
                SampleCalculateHelper.calculateSampleSizeOfEachPartition(5L, offsetMap);

        assertPartitionSample(result, 0, 0L);
        assertPartitionSample(result, 1, 3L);
        assertPartitionSample(result, 2, 2L);
        assertTotalEquals(5L, result);
    }

    @Test
    public void testSmallSampleWithEmptyPartitions() {
        // partition-0 和 partition-1 为空，只有 partition-2 有数据
        OffsetMap offsetMap = buildOffsetMap(0, 0, 100);

        Map<KafkaTopicPartition, Long> result =
                SampleCalculateHelper.calculateSampleSizeOfEachPartition(1L, offsetMap);

        assertPartitionSample(result, 0, 0L);
        assertPartitionSample(result, 1, 0L);
        assertPartitionSample(result, 2, 1L);
        assertTotalEquals(1L, result);
    }

    @Test
    public void testCappedPartitionRedistributes() {
        // partition-0 只有 2 条，partition-1/2 各有 100 条
        OffsetMap offsetMap = buildOffsetMap(2, 100, 100);

        Map<KafkaTopicPartition, Long> result =
                SampleCalculateHelper.calculateSampleSizeOfEachPartition(10L, offsetMap);

        // 第1轮: share=3, extra=1 → p0=min(4,2)=2, p1=3, p2=3, remaining=2
        // 第2轮: eligible=[p1,p2], share=1 → p1=4, p2=4
        assertPartitionSample(result, 0, 2L);
        assertPartitionSample(result, 1, 4L);
        assertPartitionSample(result, 2, 4L);
        assertTotalEquals(10L, result);
    }

    @Test
    public void testMultipleCappedPartitions() {
        // partition-0 有 1 条, partition-1 有 3 条, partition-2 有 100 条
        OffsetMap offsetMap = buildOffsetMap(1, 3, 100);

        Map<KafkaTopicPartition, Long> result =
                SampleCalculateHelper.calculateSampleSizeOfEachPartition(15L, offsetMap);

        // p0 被 cap 到 1, p1 被 cap 到 3, 剩余全部给 p2
        assertPartitionSample(result, 0, 1L);
        assertPartitionSample(result, 1, 3L);
        assertPartitionSample(result, 2, 11L);
        assertTotalEquals(15L, result);
    }

    @Test
    public void testAllPartitionsEmpty() {
        OffsetMap offsetMap = buildOffsetMap(0, 0, 0);

        Map<KafkaTopicPartition, Long> result =
                SampleCalculateHelper.calculateSampleSizeOfEachPartition(10L, offsetMap);

        assertPartitionSample(result, 0, 0L);
        assertPartitionSample(result, 1, 0L);
        assertPartitionSample(result, 2, 0L);
    }

    @Test
    public void testSampleExceedsTotalCapacity() {
        OffsetMap offsetMap = buildOffsetMap(10, 20, 30);

        Map<KafkaTopicPartition, Long> result =
                SampleCalculateHelper.calculateSampleSizeOfEachPartition(100L, offsetMap);

        // 每个分区分配到各自最大容量
        assertPartitionSample(result, 0, 10L);
        assertPartitionSample(result, 1, 20L);
        assertPartitionSample(result, 2, 30L);
        assertTotalEquals(60L, result);
    }

    @Test
    public void testSinglePartition() {
        OffsetMap offsetMap = buildOffsetMap(100);

        Map<KafkaTopicPartition, Long> result =
                SampleCalculateHelper.calculateSampleSizeOfEachPartition(10L, offsetMap);

        assertPartitionSample(result, 0, 10L);
        assertTotalEquals(10L, result);
    }

    @Test
    public void testSinglePartitionCapped() {
        OffsetMap offsetMap = buildOffsetMap(5);

        Map<KafkaTopicPartition, Long> result =
                SampleCalculateHelper.calculateSampleSizeOfEachPartition(10L, offsetMap);

        assertPartitionSample(result, 0, 5L);
    }

    // ======================== rebuildAssignedPartitionsWithInitialOffsets ========================

    @Test
    public void testRebuildOffsetsWithRemainder() {
        OffsetMap offsetMap = buildOffsetMap(100, 100, 100);
        Map<KafkaTopicPartition, Long> assigned = new HashMap<>();
        assigned.put(partition(0), 0L);
        assigned.put(partition(1), 0L);
        assigned.put(partition(2), 0L);

        Map<KafkaTopicPartition, Long> offsets =
                SampleCalculateHelper.rebuildAssignedPartitionsWithInitialOffsets(
                        offsetMap, 10L, assigned);

        // 分配: p0=4, p1=3, p2=3
        // offset = latest - sample - 1
        assertEquals(Long.valueOf(100 - 4 - 1), offsets.get(partition(0)));
        assertEquals(Long.valueOf(100 - 3 - 1), offsets.get(partition(1)));
        assertEquals(Long.valueOf(100 - 3 - 1), offsets.get(partition(2)));
    }

    @Test
    public void testRebuildOffsetsWithCappedPartition() {
        // partition-0: earliest=50, latest=52 (capacity=2)
        // partition-1: earliest=0, latest=100 (capacity=100)
        OffsetMap offsetMap = new OffsetMap();
        offsetMap.setEarliest(partition(0), 50L);
        offsetMap.setLatest(partition(0), 52L);
        offsetMap.setEarliest(partition(1), 0L);
        offsetMap.setLatest(partition(1), 100L);

        Map<KafkaTopicPartition, Long> assigned = new HashMap<>();
        assigned.put(partition(0), 0L);
        assigned.put(partition(1), 0L);

        Map<KafkaTopicPartition, Long> offsets =
                SampleCalculateHelper.rebuildAssignedPartitionsWithInitialOffsets(
                        offsetMap, 10L, assigned);

        // 分配: p0=2(capped), p1=8
        // p0: capacity(2) >= sample(2), offset = 52 - 2 - 1 = 49
        // p1: capacity(100) >= sample(8), offset = 100 - 8 - 1 = 91
        assertEquals(Long.valueOf(49), offsets.get(partition(0)));
        assertEquals(Long.valueOf(91), offsets.get(partition(1)));
    }

    // ======================== Helpers ========================

    private static KafkaTopicPartition partition(int id) {
        return new KafkaTopicPartition(TOPIC, id);
    }

    /**
     * Build an OffsetMap where each partition starts at offset 0 and has the given capacity
     * (latest = capacity).
     */
    private static OffsetMap buildOffsetMap(long... capacities) {
        OffsetMap offsetMap = new OffsetMap();
        for (int i = 0; i < capacities.length; i++) {
            KafkaTopicPartition p = partition(i);
            offsetMap.setEarliest(p, 0L);
            offsetMap.setLatest(p, capacities[i]);
        }
        return offsetMap;
    }

    private static void assertPartitionSample(
            Map<KafkaTopicPartition, Long> result, int partitionId, Long expected) {
        assertEquals(
                "partition-" + partitionId + " sample size",
                expected,
                result.get(partition(partitionId)));
    }

    private static void assertTotalEquals(long expected, Map<KafkaTopicPartition, Long> result) {
        long total = result.values().stream().mapToLong(Long::longValue).sum();
        assertEquals("total sample size", expected, total);
    }
}
