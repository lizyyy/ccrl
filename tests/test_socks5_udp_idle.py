#!/usr/bin/env python3
"""
test_socks5_udp_idle.py - Verify SOCKS5 UDP ASSOCIATE idle timeout.

Usage:
    # 1. Create 3proxy.cfg with a short timeout:
    #      socks5udpto 5
    #      auth none
    #      socks -p1080
    #
    # 2. Start a UDP echo server on localhost:9999:
    #      python3 -c "import socket;s=socket.socket(socket.AF_INET,socket.SOCK_DGRAM);s.bind(('127.0.0.1',9999));
    #          [s.sendto(*s.recvfrom(4096)) for _ in iter(int,1)]"
    #
    # 3. Run this test:
    #      python3 test_socks5_udp_idle.py [--proxy 127.0.0.1:1080] [--target 127.0.0.1:9999] [--idle 7]

import argparse
import socket
import struct
import sys
import time


def socks5_udp_associate(proxy_host, proxy_port, timeout=10):
    """
    Perform SOCKS5 handshake and UDP ASSOCIATE.
    Returns (tcp_ctrl_sock, udp_bind_addr, udp_bind_port).
    """
    tcp = socket.create_connection((proxy_host, proxy_port), timeout=timeout)

    # Greeting: VER=5, NMETHODS=1, METHOD=0 (no auth)
    tcp.sendall(b"\x05\x01\x00")
    resp = tcp.recv(2)
    assert resp == b"\x05\x00", f"Auth failed: {resp.hex()}"

    # UDP ASSOCIATE: VER=5, CMD=3, RSV=0, ATYP=1(IPv4), ADDR=0.0.0.0, PORT=0
    tcp.sendall(b"\x05\x03\x00\x01\x00\x00\x00\x00\x00\x00")
    resp = tcp.recv(256)
    assert len(resp) >= 10 and resp[0] == 5 and resp[1] == 0, \
        f"UDP ASSOCIATE failed: {resp.hex()}"

    # Parse bound UDP address
    atyp = resp[3]
    if atyp == 1:  # IPv4
        bind_addr = socket.inet_ntoa(resp[4:8])
        bind_port = struct.unpack("!H", resp[8:10])[0]
    elif atyp == 4:  # IPv6
        bind_addr = socket.inet_ntop(socket.AF_INET6, resp[4:20])
        bind_port = struct.unpack("!H", resp[20:22])[0]
    else:
        raise RuntimeError(f"Unsupported ATYP: {atyp}")

    return tcp, bind_addr, bind_port


def build_socks5_udp_header(dst_addr, dst_port):
    """Build a SOCKS5 UDP relay header for an IPv4 destination."""
    addr_bytes = socket.inet_aton(dst_addr)
    return b"\x00\x00\x00\x01" + addr_bytes + struct.pack("!H", dst_port)


def parse_socks5_udp_header(data):
    """Parse SOCKS5 UDP relay header, return (addr, port, payload_offset)."""
    if len(data) < 10 or data[0:3] != b"\x00\x00\x00":
        return None, None, -1
    atyp = data[3]
    if atyp == 1:  # IPv4
        addr = socket.inet_ntoa(data[4:8])
        port = struct.unpack("!H", data[8:10])[0]
        return addr, port, 10
    elif atyp == 4:  # IPv6
        addr = socket.inet_ntop(socket.AF_INET6, data[4:20])
        port = struct.unpack("!H", data[20:22])[0]
        return addr, port, 22
    return None, None, -1


def main():
    parser = argparse.ArgumentParser(description="Test SOCKS5 UDP idle timeout")
    parser.add_argument("--proxy", default="127.0.0.1:1080", help="SOCKS5 proxy address")
    parser.add_argument("--target", default="127.0.0.1:9999", help="UDP echo target address")
    parser.add_argument("--idle", type=int, default=7, help="Seconds to idle (should be > server timeout)")
    args = parser.parse_args()

    proxy_host, proxy_port = args.proxy.rsplit(":", 1)
    proxy_port = int(proxy_port)
    target_host, target_port = args.target.rsplit(":", 1)
    target_port = int(target_port)

    # --- Phase 1: establish first UDP ASSOCIATE and send data ---
    print(f"[*] Connecting to SOCKS5 proxy {proxy_host}:{proxy_port} ...")
    tcp1, bind_addr, bind_port = socks5_udp_associate(proxy_host, proxy_port)
    print(f"[+] UDP ASSOCIATE bound: {bind_addr}:{bind_port}")

    # Create local UDP socket and send through the relay
    udp = socket.socket(socket.AF_INET, socket.SOCK_DGRAM)
    udp.settimeout(3.0)

    payload = b"HELLO_SOCKS5_UDP"
    hdr = build_socks5_udp_header(target_host, target_port)
    udp.sendto(hdr + payload, (bind_addr, bind_port))
    print(f"[+] Sent {len(payload)} bytes to {target_host}:{target_port} via relay")

    try:
        data, _ = udp.recvfrom(4096)
        raddr, rport, off = parse_socks5_udp_header(data)
        if off > 0 and data[off:] == payload:
            print(f"[+] Echo received from {raddr}:{rport} — relay works")
        else:
            print(f"[-] Unexpected response: {data.hex()}")
    except socket.timeout:
        print("[!] No echo received (target echo server may not be running)")

    # --- Phase 2: idle and wait for timeout ---
    print(f"[*] Idling for {args.idle}s (waiting for server-side idle timeout) ...")
    time.sleep(args.idle)

    # Try sending again on the same association
    print("[*] Attempting to send on the SAME UDP association after idle ...")
    try:
        udp.sendto(hdr + b"AFTER_IDLE", (bind_addr, bind_port))
        data, _ = udp.recvfrom(4096)
        if data:
            print("[!] Server still relayed — idle timeout may not have fired yet")
            print("    (Increase --idle or decrease server socks5udpto value)")
            still_alive = True
        else:
            still_alive = False
    except (socket.timeout, ConnectionRefusedError, OSError):
        still_alive = False

    if not still_alive:
        print("[+] No response — idle timeout appears to have closed the session")

    # Clean up first association
    try:
        tcp1.close()
    except OSError:
        pass
    udp.close()

    # --- Phase 3: verify new associations still work ---
    print("[*] Opening a NEW UDP ASSOCIATE to verify server is still healthy ...")
    try:
        tcp2, bind2_addr, bind2_port = socks5_udp_associate(proxy_host, proxy_port)
        print(f"[+] New UDP ASSOCIATE bound: {bind2_addr}:{bind2_port}")

        udp2 = socket.socket(socket.AF_INET, socket.SOCK_DGRAM)
        udp2.settimeout(3.0)
        udp2.sendto(hdr + b"NEW_SESSION", (bind2_addr, bind2_port))

        data, _ = udp2.recvfrom(4096)
        raddr, rport, off = parse_socks5_udp_header(data)
        if off > 0 and data[off:] == b"NEW_SESSION":
            print(f"[+] New session relay works — server is healthy")
            ok = True
        else:
            print(f"[-] Unexpected response on new session: {data.hex()}")
            ok = False
        udp2.close()
        tcp2.close()
    except Exception as e:
        print(f"[-] Could not open new association: {e}")
        ok = False

    print()
    if not still_alive and ok:
        print("=== PASS: idle timeout closed session, new sessions work ===")
        sys.exit(0)
    elif still_alive:
        print("=== INCONCLUSIVE: session may still be alive (adjust --idle) ===")
        sys.exit(2)
    else:
        print("=== FAIL: server not healthy after timeout ===")
        sys.exit(1)


if __name__ == "__main__":
    main()
