package io.hypersistence.utils.hibernate.type.array.internal;

import org.junit.Test;

import java.math.BigDecimal;

import static org.junit.Assert.*;

/**
 * Unit tests for {@link ArrayUtil#unwrapArray(Object[], Class)},
 * verifying compatibility with JDBC drivers that return arbitrary
 * {@link Number} subclasses instead of the exact wrapper type.
 */
public class ArrayUtilTest {

    // ── int[] ────────────────────────────────────────────────────────

    @Test
    public void unwrapIntArrayWithExactWrappers() {
        Object[] input = {1, 2, 3};
        int[] result = ArrayUtil.unwrapArray(input, int[].class);
        assertArrayEquals(new int[]{1, 2, 3}, result);
    }

    @Test
    public void unwrapIntArrayWithLongElements() {
        // Some JDBC drivers return Long for SMALLINT/INTEGER columns
        Object[] input = {10L, 20L, 30L};
        int[] result = ArrayUtil.unwrapArray(input, int[].class);
        assertArrayEquals(new int[]{10, 20, 30}, result);
    }

    @Test
    public void unwrapIntArrayWithBigDecimalElements() {
        Object[] input = {new BigDecimal("100"), new BigDecimal("200")};
        int[] result = ArrayUtil.unwrapArray(input, int[].class);
        assertArrayEquals(new int[]{100, 200}, result);
    }

    @Test
    public void unwrapIntArrayWithMixedNumberTypes() {
        Object[] input = {1, 2L, (short) 3, new BigDecimal("4"), 5.9f};
        int[] result = ArrayUtil.unwrapArray(input, int[].class);
        assertArrayEquals(new int[]{1, 2, 3, 4, 5}, result);
    }

    @Test
    public void unwrapIntArrayWithNullElements() {
        Object[] input = {1, null, 3, null};
        int[] result = ArrayUtil.unwrapArray(input, int[].class);
        assertArrayEquals(new int[]{1, 0, 3, 0}, result);
    }

    @Test
    public void unwrapIntArrayAllNulls() {
        Object[] input = {null, null, null};
        int[] result = ArrayUtil.unwrapArray(input, int[].class);
        assertArrayEquals(new int[]{0, 0, 0}, result);
    }

    @Test
    public void unwrapIntArrayEmpty() {
        Object[] input = {};
        int[] result = ArrayUtil.unwrapArray(input, int[].class);
        assertArrayEquals(new int[]{}, result);
    }

    // ── long[] ───────────────────────────────────────────────────────

    @Test
    public void unwrapLongArrayWithExactWrappers() {
        Object[] input = {1L, 2L, 3L};
        long[] result = ArrayUtil.unwrapArray(input, long[].class);
        assertArrayEquals(new long[]{1L, 2L, 3L}, result);
    }

    @Test
    public void unwrapLongArrayWithIntegerElements() {
        // Some JDBC drivers return Integer instead of Long
        Object[] input = {10, 20, 30};
        long[] result = ArrayUtil.unwrapArray(input, long[].class);
        assertArrayEquals(new long[]{10L, 20L, 30L}, result);
    }

    @Test
    public void unwrapLongArrayWithBigDecimalElements() {
        Object[] input = {new BigDecimal("9999999999"), new BigDecimal("-1")};
        long[] result = ArrayUtil.unwrapArray(input, long[].class);
        assertArrayEquals(new long[]{9999999999L, -1L}, result);
    }

    @Test
    public void unwrapLongArrayWithNullElements() {
        Object[] input = {1L, null, 3L};
        long[] result = ArrayUtil.unwrapArray(input, long[].class);
        assertArrayEquals(new long[]{1L, 0L, 3L}, result);
    }

    // ── short[] ──────────────────────────────────────────────────────

    @Test
    public void unwrapShortArrayWithIntegerElements() {
        // JDBC drivers may return Integer for SMALLINT columns
        Object[] input = {1, 2, 3};
        short[] result = ArrayUtil.unwrapArray(input, short[].class);
        assertArrayEquals(new short[]{1, 2, 3}, result);
    }

    @Test
    public void unwrapShortArrayWithLongElements() {
        Object[] input = {10L, 20L};
        short[] result = ArrayUtil.unwrapArray(input, short[].class);
        assertArrayEquals(new short[]{10, 20}, result);
    }

    @Test
    public void unwrapShortArrayWithNullElements() {
        Object[] input = {(short) 1, null, (short) 3};
        short[] result = ArrayUtil.unwrapArray(input, short[].class);
        assertArrayEquals(new short[]{1, 0, 3}, result);
    }

    // ── byte[] ───────────────────────────────────────────────────────

    @Test
    public void unwrapByteArrayWithIntegerElements() {
        // JDBC drivers may return Integer for TINYINT columns
        Object[] input = {1, 2, 3};
        byte[] result = ArrayUtil.unwrapArray(input, byte[].class);
        assertArrayEquals(new byte[]{1, 2, 3}, result);
    }

    @Test
    public void unwrapByteArrayWithShortElements() {
        Object[] input = {(short) 10, (short) 20};
        byte[] result = ArrayUtil.unwrapArray(input, byte[].class);
        assertArrayEquals(new byte[]{10, 20}, result);
    }

    @Test
    public void unwrapByteArrayWithNullElements() {
        Object[] input = {(byte) 1, null, (byte) 3};
        byte[] result = ArrayUtil.unwrapArray(input, byte[].class);
        assertArrayEquals(new byte[]{1, 0, 3}, result);
    }

    // ── float[] ──────────────────────────────────────────────────────

    @Test
    public void unwrapFloatArrayWithExactWrappers() {
        Object[] input = {1.1f, 2.2f};
        float[] result = ArrayUtil.unwrapArray(input, float[].class);
        assertEquals(1.1f, result[0], 0.001f);
        assertEquals(2.2f, result[1], 0.001f);
    }

    @Test
    public void unwrapFloatArrayWithDoubleElements() {
        Object[] input = {1.5, 2.5};
        float[] result = ArrayUtil.unwrapArray(input, float[].class);
        assertEquals(1.5f, result[0], 0.001f);
        assertEquals(2.5f, result[1], 0.001f);
    }

    @Test
    public void unwrapFloatArrayWithIntegerElements() {
        Object[] input = {1, 2};
        float[] result = ArrayUtil.unwrapArray(input, float[].class);
        assertEquals(1.0f, result[0], 0.001f);
        assertEquals(2.0f, result[1], 0.001f);
    }

    @Test
    public void unwrapFloatArrayWithNullElements() {
        Object[] input = {1.0f, null, 3.0f};
        float[] result = ArrayUtil.unwrapArray(input, float[].class);
        assertEquals(1.0f, result[0], 0.001f);
        assertEquals(0.0f, result[1], 0.001f);
        assertEquals(3.0f, result[2], 0.001f);
    }

    // ── double[] ─────────────────────────────────────────────────────

    @Test
    public void unwrapDoubleArrayWithExactWrappers() {
        Object[] input = {1.1, 2.2};
        double[] result = ArrayUtil.unwrapArray(input, double[].class);
        assertArrayEquals(new double[]{1.1, 2.2}, result, 0.0001);
    }

    @Test
    public void unwrapDoubleArrayWithFloatElements() {
        Object[] input = {1.5f, 2.5f};
        double[] result = ArrayUtil.unwrapArray(input, double[].class);
        assertEquals(1.5, result[0], 0.01);
        assertEquals(2.5, result[1], 0.01);
    }

    @Test
    public void unwrapDoubleArrayWithBigDecimalElements() {
        Object[] input = {new BigDecimal("3.14159"), new BigDecimal("2.71828")};
        double[] result = ArrayUtil.unwrapArray(input, double[].class);
        assertEquals(3.14159, result[0], 0.00001);
        assertEquals(2.71828, result[1], 0.00001);
    }

    @Test
    public void unwrapDoubleArrayWithIntegerElements() {
        Object[] input = {1, 2, 3};
        double[] result = ArrayUtil.unwrapArray(input, double[].class);
        assertArrayEquals(new double[]{1.0, 2.0, 3.0}, result, 0.0001);
    }

    @Test
    public void unwrapDoubleArrayWithNullElements() {
        Object[] input = {1.0, null, 3.0};
        double[] result = ArrayUtil.unwrapArray(input, double[].class);
        assertArrayEquals(new double[]{1.0, 0.0, 3.0}, result, 0.0001);
    }

    // ── boolean[] ────────────────────────────────────────────────────

    @Test
    public void unwrapBooleanArrayWithExactWrappers() {
        Object[] input = {Boolean.TRUE, Boolean.FALSE, Boolean.TRUE};
        boolean[] result = ArrayUtil.unwrapArray(input, boolean[].class);
        assertArrayEquals(new boolean[]{true, false, true}, result);
    }

    @Test
    public void unwrapBooleanArrayWithNumberElements() {
        // Some JDBC drivers represent boolean as 0/1 numeric
        Object[] input = {1, 0, 1L, BigDecimal.ZERO};
        boolean[] result = ArrayUtil.unwrapArray(input, boolean[].class);
        assertArrayEquals(new boolean[]{true, false, true, false}, result);
    }

    @Test
    public void unwrapBooleanArrayWithNullElements() {
        Object[] input = {Boolean.TRUE, null, Boolean.FALSE};
        boolean[] result = ArrayUtil.unwrapArray(input, boolean[].class);
        assertArrayEquals(new boolean[]{true, false, false}, result);
    }

    // ── char[] ───────────────────────────────────────────────────────

    @Test
    public void unwrapCharArrayWithExactWrappers() {
        Object[] input = {'A', 'B', 'C'};
        char[] result = ArrayUtil.unwrapArray(input, char[].class);
        assertArrayEquals(new char[]{'A', 'B', 'C'}, result);
    }

    @Test
    public void unwrapCharArrayWithStringElements() {
        Object[] input = {"X", "Y"};
        char[] result = ArrayUtil.unwrapArray(input, char[].class);
        assertArrayEquals(new char[]{'X', 'Y'}, result);
    }

    @Test
    public void unwrapCharArrayWithNumberElements() {
        Object[] input = {65, 66};
        char[] result = ArrayUtil.unwrapArray(input, char[].class);
        assertArrayEquals(new char[]{'A', 'B'}, result);
    }

    @Test
    public void unwrapCharArrayWithNullElements() {
        Object[] input = {'A', null, 'C'};
        char[] result = ArrayUtil.unwrapArray(input, char[].class);
        assertArrayEquals(new char[]{'A', 0, 'C'}, result);
    }
}
