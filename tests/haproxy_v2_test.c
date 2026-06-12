/*
   Verification for the PROXY protocol v2 (binary) header parser used by the
   -H (HAProxy) option. It crafts v2 headers in memory and checks that
   haproxy_v2() recovers the real client / destination IPv4 and IPv6 addresses
   and ports, and that it behaves safely for the LOCAL command, trailing TLVs,
   truncated buffers and non-v2 (v1 text) input.

   Build & run:  sh tests/run_haproxy_v2_test.sh
   or directly:  cc tests/haproxy_v2_test.c -o /tmp/t && /tmp/t
*/

#include <stdio.h>
#include <string.h>
#include <arpa/inet.h>

#include "../src/haproxyv2.h"

static int failures = 0;

#define CHECK(cond, msg) do { \
	if(cond){ printf("PASS: %s\n", (msg)); } \
	else { printf("FAIL: %s\n", (msg)); failures++; } \
} while(0)

/* Assemble a PROXY protocol v2 header into out, returning its length. */
static int build_v2(unsigned char *out, int cmd, int fam, int proto,
                    const unsigned char *addr, int addrlen){
	int n = 0;
	memcpy(out, HAPROXY_V2_SIG, HAPROXY_V2_SIGLEN);
	n += HAPROXY_V2_SIGLEN;
	out[n++] = (unsigned char)(0x20 | (cmd & 0x0F));        /* version 2 + cmd */
	out[n++] = (unsigned char)(((fam & 0x0F) << 4) | (proto & 0x0F));
	out[n++] = (unsigned char)((addrlen >> 8) & 0xFF);
	out[n++] = (unsigned char)(addrlen & 0xFF);
	if(addrlen){ memcpy(out + n, addr, (size_t)addrlen); n += addrlen; }
	return n;
}

static void test_ipv4(void){
	unsigned char block[64], frame[128];
	struct sockaddr_storage src, dst;
	struct sockaddr_in *s4, *d4;
	struct in_addr a;
	uint16_t port;
	int len, n = 0;

	inet_pton(AF_INET, "192.0.2.10", &a);  memcpy(block + n, &a, 4); n += 4;
	inet_pton(AF_INET, "198.51.100.5", &a); memcpy(block + n, &a, 4); n += 4;
	port = htons(51000); memcpy(block + n, &port, 2); n += 2;
	port = htons(443);   memcpy(block + n, &port, 2); n += 2;

	len = build_v2(frame, 1 /*PROXY*/, 1 /*INET*/, 1 /*STREAM*/, block, n);

	CHECK(haproxy_v2(frame, len, &src, &dst) == 16 + 12, "ipv4: frame length");
	s4 = (struct sockaddr_in *)&src;
	d4 = (struct sockaddr_in *)&dst;
	CHECK(s4->sin_family == AF_INET, "ipv4: src family");
	inet_pton(AF_INET, "192.0.2.10", &a);
	CHECK(s4->sin_addr.s_addr == a.s_addr, "ipv4: src address");
	CHECK(ntohs(s4->sin_port) == 51000, "ipv4: src port");
	inet_pton(AF_INET, "198.51.100.5", &a);
	CHECK(d4->sin_addr.s_addr == a.s_addr, "ipv4: dst address");
	CHECK(ntohs(d4->sin_port) == 443, "ipv4: dst port");
}

static void test_ipv6(void){
	unsigned char block[64], frame[128];
	struct sockaddr_storage src, dst;
	struct sockaddr_in6 *s6, *d6;
	struct in6_addr a;
	uint16_t port;
	int len, n = 0;

	inet_pton(AF_INET6, "2001:db8::1", &a);  memcpy(block + n, &a, 16); n += 16;
	inet_pton(AF_INET6, "2001:db8::2", &a);  memcpy(block + n, &a, 16); n += 16;
	port = htons(51000); memcpy(block + n, &port, 2); n += 2;
	port = htons(8443);  memcpy(block + n, &port, 2); n += 2;

	len = build_v2(frame, 1 /*PROXY*/, 2 /*INET6*/, 1 /*STREAM*/, block, n);

	CHECK(haproxy_v2(frame, len, &src, &dst) == 16 + 36, "ipv6: frame length");
	s6 = (struct sockaddr_in6 *)&src;
	d6 = (struct sockaddr_in6 *)&dst;
	CHECK(s6->sin6_family == AF_INET6, "ipv6: src family");
	inet_pton(AF_INET6, "2001:db8::1", &a);
	CHECK(memcmp(&s6->sin6_addr, &a, 16) == 0, "ipv6: src address");
	CHECK(ntohs(s6->sin6_port) == 51000, "ipv6: src port");
	inet_pton(AF_INET6, "2001:db8::2", &a);
	CHECK(memcmp(&d6->sin6_addr, &a, 16) == 0, "ipv6: dst address");
	CHECK(ntohs(d6->sin6_port) == 8443, "ipv6: dst port");
}

static void test_ipv4_with_tlv(void){
	unsigned char block[64], frame[128];
	struct sockaddr_storage src, dst;
	struct in_addr a;
	uint16_t port;
	int len, n = 0;

	inet_pton(AF_INET, "203.0.113.7", &a); memcpy(block + n, &a, 4); n += 4;
	inet_pton(AF_INET, "203.0.113.9", &a); memcpy(block + n, &a, 4); n += 4;
	port = htons(40000); memcpy(block + n, &port, 2); n += 2;
	port = htons(80);    memcpy(block + n, &port, 2); n += 2;
	/* a 4-byte TLV after the addresses (type + 2-byte len + 1-byte value) */
	block[n++] = 0x03; block[n++] = 0x00; block[n++] = 0x01; block[n++] = 0xAB;

	len = build_v2(frame, 1, 1, 1, block, n);

	CHECK(haproxy_v2(frame, len, &src, &dst) == 16 + 16, "ipv4+tlv: frame length");
	inet_pton(AF_INET, "203.0.113.7", &a);
	CHECK(((struct sockaddr_in *)&src)->sin_addr.s_addr == a.s_addr,
	      "ipv4+tlv: src address parsed past TLV");
	CHECK(ntohs(((struct sockaddr_in *)&src)->sin_port) == 40000,
	      "ipv4+tlv: src port parsed past TLV");
}

static void test_local(void){
	unsigned char frame[32];
	struct sockaddr_storage src, dst;
	int len = build_v2(frame, 0 /*LOCAL*/, 0 /*UNSPEC*/, 0, NULL, 0);

	CHECK(haproxy_v2(frame, len, &src, &dst) == 16, "local: frame length");
	CHECK(src.ss_family == AF_UNSPEC, "local: src left unspecified");
	CHECK(dst.ss_family == AF_UNSPEC, "local: dst left unspecified");
}

static void test_truncated(void){
	unsigned char block[16], frame[128];
	struct sockaddr_storage src, dst;

	memset(block, 0x11, sizeof(block));
	build_v2(frame, 1, 1, 1, block, 12);   /* advertises 12 addr bytes */

	/* Only 8 of the 12 address bytes are available to the parser. */
	CHECK(haproxy_v2(frame, 16 + 8, &src, &dst) == 16 + 12,
	      "truncated: advertised frame length still reported");
	CHECK(src.ss_family == AF_UNSPEC,
	      "truncated: no address set when block incomplete");
}

static void test_not_v2(void){
	const char *v1 = "PROXY TCP4 192.0.2.10 198.51.100.5 51000 443\r\n";
	struct sockaddr_storage src, dst;

	CHECK(haproxy_v2((const unsigned char *)v1, (int)strlen(v1), &src, &dst) == 0,
	      "v1 text: rejected by v2 parser (signature mismatch)");
	CHECK(src.ss_family == AF_UNSPEC, "v1 text: src left unspecified");
}

int main(void){
	test_ipv4();
	test_ipv6();
	test_ipv4_with_tlv();
	test_local();
	test_truncated();
	test_not_v2();

	if(failures){
		printf("\n%d check(s) FAILED\n", failures);
		return 1;
	}
	printf("\nAll checks passed\n");
	return 0;
}
