package io.hypersistence.utils.hibernate.type.util;

import tools.jackson.databind.ObjectMapper;
import tools.jackson.databind.json.JsonMapper;
import org.junit.Test;

import java.util.Collections;
import java.util.Set;
import java.util.concurrent.ConcurrentHashMap;
import java.util.concurrent.CyclicBarrier;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.Executors;
import java.util.concurrent.TimeUnit;
import java.util.concurrent.atomic.AtomicInteger;

import static org.junit.Assert.assertEquals;
import static org.junit.Assert.assertTrue;

public class ObjectMapperWrapperConcurrencyTest {

    @Test
    public void testConcurrentGetObjectMapper_supplierCalledOnce() throws Exception {
        final int threadCount = 100;
        final AtomicInteger supplierCallCount = new AtomicInteger(0);
        final Set<ObjectMapper> objectMapperInstances = Collections.newSetFromMap(new ConcurrentHashMap<>());

        ObjectMapperSupplier supplier = () -> {
            supplierCallCount.incrementAndGet();
            try {
                Thread.sleep(10);
            } catch (InterruptedException e) {
                Thread.currentThread().interrupt();
            }
            return JsonMapper.builder().build();
        };

        ObjectMapperWrapper wrapper = new ObjectMapperWrapper(supplier);

        CyclicBarrier barrier = new CyclicBarrier(threadCount);
        ExecutorService executor = Executors.newFixedThreadPool(threadCount);

        for (int i = 0; i < threadCount; i++) {
            executor.submit(() -> {
                try {
                    barrier.await();
                    ObjectMapper mapper = wrapper.getObjectMapper();
                    objectMapperInstances.add(mapper);
                } catch (Exception e) {
                    throw new RuntimeException(e);
                }
            });
        }

        executor.shutdown();
        assertTrue("Executor did not terminate in time", executor.awaitTermination(10, TimeUnit.SECONDS));

        assertEquals("Supplier should be called exactly once", 1, supplierCallCount.get());
        assertEquals("All threads should receive the same ObjectMapper instance", 1, objectMapperInstances.size());
    }

    @Test
    public void testConcurrentReadAndWriteOperations() throws Exception {
        final int threadCount = 50;
        final AtomicInteger supplierCallCount = new AtomicInteger(0);

        ObjectMapperSupplier supplier = () -> {
            supplierCallCount.incrementAndGet();
            return JsonMapper.builder().build();
        };

        ObjectMapperWrapper wrapper = new ObjectMapperWrapper(supplier);

        CyclicBarrier barrier = new CyclicBarrier(threadCount);
        ExecutorService executor = Executors.newFixedThreadPool(threadCount);

        for (int i = 0; i < threadCount; i++) {
            final int threadId = i;
            executor.submit(() -> {
                try {
                    barrier.await();
                    TestEntity entity = new TestEntity();
                    entity.id = threadId;
                    entity.name = "Thread-" + threadId;

                    String json = wrapper.toString(entity);
                    TestEntity deserialized = wrapper.fromString(json, TestEntity.class);

                    assertEquals(threadId, deserialized.id);
                    assertEquals("Thread-" + threadId, deserialized.name);
                } catch (Exception e) {
                    throw new RuntimeException(e);
                }
            });
        }

        executor.shutdown();
        assertTrue("Executor did not terminate in time", executor.awaitTermination(10, TimeUnit.SECONDS));

        assertEquals("Supplier should be called exactly once", 1, supplierCallCount.get());
    }

    public static class TestEntity {
        public int id;
        public String name;
    }
}
