package io.hypersistence.utils.hibernate.type.util;

import tools.jackson.databind.ObjectMapper;
import tools.jackson.databind.json.JsonMapper;
import org.junit.Test;

import java.util.ArrayList;
import java.util.List;
import java.util.concurrent.CountDownLatch;
import java.util.concurrent.atomic.AtomicInteger;

import static org.junit.Assert.assertEquals;
import static org.junit.Assert.assertSame;
import static org.junit.Assert.assertTrue;

public class ObjectMapperWrapperTest {

    @Test
    public void testObjectMapperDefaultInstance() {
        ObjectMapper objectMapper = ObjectMapperWrapper.INSTANCE.getObjectMapper();

        assertTrue(
            objectMapper.registeredModules().stream()
                        .anyMatch(m -> "tools.jackson.module.kotlin.KotlinModule".equals(m.getModuleName()))
        );
    }

    @Test
    public void testSupplierCalledExactlyOnceUnderConcurrency() throws InterruptedException {
        int threadCount = 64;
        AtomicInteger supplierCallCount = new AtomicInteger(0);
        ObjectMapperWrapper wrapper = new ObjectMapperWrapper(
            (ObjectMapperSupplier) () -> {
                supplierCallCount.incrementAndGet();
                return JsonMapper.builder().build();
            }
        );

        CountDownLatch startLatch = new CountDownLatch(1);
        CountDownLatch doneLatch = new CountDownLatch(threadCount);
        List<ObjectMapper> results = new ArrayList<>(threadCount);
        for (int i = 0; i < threadCount; i++) {
            results.add(null);
        }

        for (int i = 0; i < threadCount; i++) {
            final int index = i;
            new Thread(() -> {
                try {
                    startLatch.await();
                    results.set(index, wrapper.getObjectMapper());
                } catch (InterruptedException e) {
                    Thread.currentThread().interrupt();
                } finally {
                    doneLatch.countDown();
                }
            }).start();
        }

        startLatch.countDown();
        doneLatch.await();

        assertEquals(1, supplierCallCount.get());

        ObjectMapper first = results.get(0);
        for (ObjectMapper mapper : results) {
            assertSame(first, mapper);
        }
    }
}
