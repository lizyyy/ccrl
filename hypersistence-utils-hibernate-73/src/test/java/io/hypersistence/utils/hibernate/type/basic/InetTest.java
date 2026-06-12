package io.hypersistence.utils.hibernate.type.basic;

import org.hibernate.HibernateException;
import org.junit.Test;

import java.net.Inet4Address;
import java.net.Inet6Address;
import java.net.InetAddress;

import static org.junit.Assert.assertEquals;
import static org.junit.Assert.assertNotEquals;
import static org.junit.Assert.assertTrue;
import static org.junit.Assert.fail;

/**
 * Unit tests for {@link Inet}, covering IPv4, IPv6, CIDR notation,
 * invalid addresses, and value-object semantics.
 */
public class InetTest {

    // ── IPv4 ────────────────────────────────────────────────────────────

    @Test
    public void testIPv4Plain() throws Exception {
        Inet inet = new Inet("192.168.0.1");
        InetAddress result = inet.toInetAddress();
        assertTrue("Expected Inet4Address", result instanceof Inet4Address);
        assertEquals("192.168.0.1", result.getHostAddress());
    }

    @Test
    public void testIPv4WithCidr() throws Exception {
        Inet inet = new Inet("192.168.0.123/24");
        InetAddress result = inet.toInetAddress();
        assertTrue("Expected Inet4Address", result instanceof Inet4Address);
        assertEquals("192.168.0.123", result.getHostAddress());
    }

    @Test
    public void testIPv4Loopback() throws Exception {
        Inet inet = new Inet("127.0.0.1");
        InetAddress result = inet.toInetAddress();
        assertTrue("Expected Inet4Address", result instanceof Inet4Address);
        assertEquals("127.0.0.1", result.getHostAddress());
    }

    // ── IPv6 ────────────────────────────────────────────────────────────

    @Test
    public void testIPv6Compressed() throws Exception {
        Inet inet = new Inet("2001:db8::1");
        InetAddress result = inet.toInetAddress();
        assertTrue("Expected Inet6Address, got " + result.getClass().getSimpleName(),
                result instanceof Inet6Address);
        // getHostAddress() returns the expanded form on most JDKs;
        // compare InetAddress objects to be format-agnostic.
        assertEquals(InetAddress.getByName("2001:db8::1"), result);
    }

    @Test
    public void testIPv6Loopback() throws Exception {
        Inet inet = new Inet("::1");
        InetAddress result = inet.toInetAddress();
        assertTrue("Expected Inet6Address", result instanceof Inet6Address);
        assertTrue("Loopback flag", result.isLoopbackAddress());
    }

    @Test
    public void testIPv6FullNotation() throws Exception {
        Inet inet = new Inet("2001:0db8:0000:0000:0000:0000:0000:0001");
        InetAddress result = inet.toInetAddress();
        assertTrue("Expected Inet6Address", result instanceof Inet6Address);
        // The compressed and expanded forms must resolve to the same address.
        assertEquals(
                InetAddress.getByName("2001:db8::1"),
                result
        );
    }

    @Test
    public void testIPv6WithCidr() throws Exception {
        Inet inet = new Inet("2001:db8::1/64");
        InetAddress result = inet.toInetAddress();
        assertTrue("Expected Inet6Address", result instanceof Inet6Address);
        assertEquals(InetAddress.getByName("2001:db8::1"), result);
    }

    @Test
    public void testIPv6LinkLocal() throws Exception {
        Inet inet = new Inet("fe80::1");
        InetAddress result = inet.toInetAddress();
        assertTrue("Expected Inet6Address", result instanceof Inet6Address);
        assertTrue("Link-local flag", result.isLinkLocalAddress());
    }

    // ── Invalid address ─────────────────────────────────────────────────

    @Test
    public void testInvalidAddressThrowsHibernateException() {
        // Use a name that cannot resolve via DNS (RFC 2606 reserves .invalid).
        Inet inet = new Inet("not-a-valid-address.invalid");
        try {
            inet.toInetAddress();
            fail("Expected HibernateException for unresolvable address");
        } catch (HibernateException e) {
            assertTrue("Cause should be IllegalArgumentException",
                    e.getCause() instanceof IllegalArgumentException);
        }
    }

    // ── Value-object semantics ──────────────────────────────────────────

    @Test
    public void testEqualsAndHashCode() {
        Inet a = new Inet("192.168.0.1");
        Inet b = new Inet("192.168.0.1");
        Inet c = new Inet("10.0.0.1");
        Inet d = new Inet("2001:db8::1");

        assertEquals(a, b);
        assertEquals(a.hashCode(), b.hashCode());
        assertNotEquals(a, c);
        assertNotEquals(a, d);
        assertNotEquals(a, null);
    }

    @Test
    public void testGetAddressPreservesOriginal() {
        Inet v4Cidr = new Inet("192.168.0.123/24");
        assertEquals("192.168.0.123/24", v4Cidr.getAddress());

        Inet v6Cidr = new Inet("2001:db8::1/64");
        assertEquals("2001:db8::1/64", v6Cidr.getAddress());
    }
}
