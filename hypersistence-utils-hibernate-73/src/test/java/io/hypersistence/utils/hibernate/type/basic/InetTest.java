package io.hypersistence.utils.hibernate.type.basic;

import org.hibernate.HibernateException;
import org.junit.Test;

import java.net.Inet4Address;
import java.net.Inet6Address;
import java.net.InetAddress;

import static org.junit.Assert.*;

public class InetTest {

    @Test
    public void testIPv4Plain() {
        Inet inet = new Inet("192.168.0.1");
        InetAddress address = inet.toInetAddress();
        assertInstanceOf(Inet4Address.class, address);
        assertEquals("192.168.0.1", address.getHostAddress());
    }

    @Test
    public void testIPv4WithCidr() {
        Inet inet = new Inet("192.168.0.123/24");
        InetAddress address = inet.toInetAddress();
        assertInstanceOf(Inet4Address.class, address);
        assertEquals("192.168.0.123", address.getHostAddress());
    }

    @Test
    public void testIPv6Loopback() {
        Inet inet = new Inet("::1");
        InetAddress address = inet.toInetAddress();
        assertInstanceOf(Inet6Address.class, address);
        assertEquals("0:0:0:0:0:0:0:1", address.getHostAddress());
    }

    @Test
    public void testIPv6Full() {
        Inet inet = new Inet("2001:db8::1");
        InetAddress address = inet.toInetAddress();
        assertInstanceOf(Inet6Address.class, address);
        assertEquals("2001:db8:0:0:0:0:0:1", address.getHostAddress());
    }

    @Test
    public void testIPv6WithCidr() {
        Inet inet = new Inet("2001:db8::1/64");
        InetAddress address = inet.toInetAddress();
        assertInstanceOf(Inet6Address.class, address);
        assertEquals("2001:db8:0:0:0:0:0:1", address.getHostAddress());
    }

    @Test(expected = HibernateException.class)
    public void testInvalidAddress() {
        new Inet("not-a-valid-ip").toInetAddress();
    }

    private static void assertInstanceOf(Class<?> expected, Object actual) {
        assertTrue(
            "Expected instance of " + expected.getName() + " but got " + actual.getClass().getName(),
            expected.isInstance(actual)
        );
    }
}
