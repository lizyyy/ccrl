#!/usr/bin/env python3
"""
test_proxy_protocol.py - validate PROXY protocol v1 and v2 header parsing in 3proxy.

Usage:
    python3 scripts/test_proxy_protocol.py [path-to-3proxy-binary]

Starts 3proxy (tcppm with -H) and a simple TCP sink, then sends probes:
  1. PROXY v1 text header (IPv4)
  2. PROXY v1 text header (IPv6)
  3. PROXY v2 binary header (IPv4)
  4. PROXY v2 binary header (IPv6)
  5. Plain connection (no PROXY header)
  6. PROXY v2 LOCAL command (health check)

For each probe the test checks that the 3proxy log file records the
expected client address (from the PROXY header or from the real peer).
"""

import os
import re
import signal
import socket
import struct
import subprocess
import sys
import tempfile
import threading
import time

PROXY_BIN = sys.argv[1] if len(sys.argv) > 1 else "./3proxy"
LISTEN_PORT = 13128
TARGET_PORT = 18080

# ---- PROXY protocol v2 signature (12 bytes) ----
PP2_SIG = b"\x0D\x0A\x0D\x0A\x00\x0D\x0A\x51\x55\x49\x54\x0A"


def build_v2_header(src_ip, src_port, dst_ip, dst_port,
                     is_ipv6=False, command=0x01):
    """Build a PROXY protocol v2 binary header (network byte order)."""
    version_cmd = (0x02 << 4) | command
    if is_ipv6:
        proto = 0x22
        src_bytes = socket.inet_pton(socket.AF_INET6, src_ip)
        dst_bytes = socket.inet_pton(socket.AF_INET6, dst_ip)
    else:
        proto = 0x21
        src_bytes = socket.inet_pton(socket.AF_INET, src_ip)
        dst_bytes = socket.inet_pton(socket.AF_INET, dst_ip)

    addr_block = (src_bytes + dst_bytes +
                  struct.pack("!HH", src_port, dst_port))

    return (PP2_SIG +
            struct.pack("!BBH", version_cmd, proto, len(addr_block)) +
            addr_block)


def start_target(port):
    """Start a TCP sink that accepts and discards data."""
    srv = socket.socket(socket.AF_INET, socket.SOCK_STREAM)
    srv.setsockopt(socket.SOL_SOCKET, socket.SO_REUSEADDR, 1)
    srv.bind(("127.0.0.1", port))
    srv.listen(32)

    def accept_loop():
        while True:
            try:
                c, _ = srv.accept()
                c.settimeout(2)
                try:
                    c.recv(4096)
                except Exception:
                    pass
                c.close()
            except Exception:
                break

    t = threading.Thread(target=accept_loop, daemon=True)
    t.start()
    return srv


def wait_for_port(port, timeout=5):
    """Block until a TCP port is accepting connections."""
    deadline = time.time() + timeout
    while time.time() < deadline:
        try:
            s = socket.socket(socket.AF_INET, socket.SOCK_STREAM)
            s.settimeout(1)
            s.connect(("127.0.0.1", port))
            s.close()
            return True
        except Exception:
            time.sleep(0.1)
    return False


def send_probe(port, header_bytes, payload=b"X"):
    """Connect to 3proxy, send header + payload, then close."""
    s = socket.socket(socket.AF_INET, socket.SOCK_STREAM)
    s.settimeout(5)
    try:
        s.connect(("127.0.0.1", port))
        s.sendall(header_bytes + payload)
        time.sleep(0.3)
    except Exception:
        pass
    finally:
        s.close()
    time.sleep(0.5)


def run_tests():
    log_fd, log_path = tempfile.mkstemp(prefix="3proxy_test_", suffix=".log")
    os.close(log_fd)
    cfg_fd, cfg_path = tempfile.mkstemp(prefix="3proxy_test_", suffix=".cfg")
    os.close(cfg_fd)

    # Log format: "L" prefix = local time, then "%C:%c %R:%r"
    with open(cfg_path, "w") as f:
        f.write('logformat "L%C:%c %R:%r"\n')
        f.write(f"log {log_path}\n")
        f.write("auth none\n")
        f.write("allow *\n")
        f.write(f"tcppm -H -i127.0.0.1 {LISTEN_PORT} "
                f"127.0.0.1 {TARGET_PORT}\n")

    target_srv = start_target(TARGET_PORT)
    proc = subprocess.Popen([PROXY_BIN, cfg_path],
                            stdout=subprocess.DEVNULL,
                            stderr=subprocess.DEVNULL)

    if not wait_for_port(LISTEN_PORT, timeout=5):
        print("ERROR: 3proxy did not start listening in time")
        proc.kill()
        target_srv.close()
        return 1

    passed = 0
    failed = 0

    def check(label, pattern):
        nonlocal passed, failed
        time.sleep(0.3)  # extra time for log flush
        try:
            with open(log_path) as f:
                log_text = f.read()
        except Exception:
            log_text = ""
        if re.search(pattern, log_text):
            print(f"  PASS  {label}")
            passed += 1
        else:
            print(f"  FAIL  {label}")
            print(f"        expected: {pattern}")
            print(f"        log: {log_text.strip()}")
            failed += 1
        # truncate log for next test
        open(log_path, "w").close()

    # ---- Test 1: PROXY v1 IPv4 ----
    print("Test 1: PROXY v1 IPv4 (10.0.0.1:12345 -> 10.0.0.2:80)")
    v1 = b"PROXY TCP4 10.0.0.1 10.0.0.2 12345 80\r\n"
    send_probe(LISTEN_PORT, v1)
    check("v1 IPv4 client IP:port", r"10\.0\.0\.1:12345")

    # ---- Test 2: PROXY v1 IPv6 ----
    print("Test 2: PROXY v1 IPv6 (::1:55555 -> ::2:443)")
    v1_6 = b"PROXY TCP6 ::1 ::2 55555 443\r\n"
    send_probe(LISTEN_PORT, v1_6)
    check("v1 IPv6 client IP:port", r"::1:55555")

    # ---- Test 3: PROXY v2 IPv4 ----
    print("Test 3: PROXY v2 IPv4 (192.168.1.100:54321)")
    v2_4 = build_v2_header("192.168.1.100", 54321, "10.10.10.10", 8080)
    send_probe(LISTEN_PORT, v2_4)
    check("v2 IPv4 client IP:port", r"192\.168\.1\.100:54321")

    # ---- Test 4: PROXY v2 IPv6 ----
    print("Test 4: PROXY v2 IPv6 (2001:db8::1:4369)")
    v2_6 = build_v2_header("2001:db8::1", 4369, "2001:db8::2", 8738,
                           is_ipv6=True)
    send_probe(LISTEN_PORT, v2_6)
    check("v2 IPv6 client IP:port", r"2001:db8::1:4369")

    # ---- Test 5: Plain connection ----
    print("Test 5: Plain connection (no PROXY header)")
    send_probe(LISTEN_PORT, b"")
    check("plain uses accept() addr", r"127\.0\.0\.1:\d+")

    # ---- Test 6: v2 LOCAL command ----
    print("Test 6: PROXY v2 LOCAL (health check, keep accept() addr)")
    v2_local = PP2_SIG + struct.pack("!BBH", 0x20, 0x00, 0)
    send_probe(LISTEN_PORT, v2_local)
    check("v2 LOCAL keeps accept() addr", r"127\.0\.0\.1:\d+")

    # cleanup
    proc.send_signal(signal.SIGTERM)
    try:
        proc.wait(timeout=5)
    except Exception:
        proc.kill()
    target_srv.close()
    try:
        os.unlink(log_path)
    except Exception:
        pass
    try:
        os.unlink(cfg_path)
    except Exception:
        pass

    print(f"\n=== Results: {passed} passed, {failed} failed ===")
    return 0 if failed == 0 else 1


if __name__ == "__main__":
    sys.exit(run_tests())
