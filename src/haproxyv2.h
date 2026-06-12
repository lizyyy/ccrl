/*
   3APA3A simplest proxy server
   (c) 2002-2026 by Vladimir Dubrovin <vlad@3proxy.org>

   please read License Agreement

   PROXY protocol version 2 (binary) header parser for the -H (HAProxy) option.

   This is kept free of 3proxy internals (standard socket headers only) so the
   same parsing logic is used by proxymain.c and can be exercised in isolation
   by tests/haproxy_v2_test.c.
*/

#ifndef _3PROXY_HAPROXYV2_H_
#define _3PROXY_HAPROXYV2_H_

#include <string.h>
#ifdef _WIN32
#include <winsock2.h>
#include <ws2tcpip.h>
#else
#include <sys/types.h>
#include <sys/socket.h>
#include <netinet/in.h>
#endif

/* 12-byte binary signature that starts every PROXY protocol v2 header. */
#define HAPROXY_V2_SIG    "\x0D\x0A\x0D\x0A\x00\x0D\x0A\x51\x55\x49\x54\x0A"
#define HAPROXY_V2_SIGLEN 12
/* signature (12) + ver/cmd (1) + family/proto (1) + address length (2) */
#define HAPROXY_V2_HDRLEN 16

/*
   Parse a PROXY protocol v2 header located at the start of 'buf' ('buflen'
   bytes available).

   On a PROXY command carrying an AF_INET / AF_INET6 address, '*src' is filled
   with the real client address and '*dst' with the address the client reached
   on the load balancer. For any other case (LOCAL command, unsupported address
   family, or an address block that is not fully present in 'buf') the family of
   '*src' / '*dst' is left as AF_UNSPEC, signalling the caller to keep the
   address of the directly connected peer.

   Ports and addresses in the v2 header are already in network byte order, so
   they are copied verbatim into the sockaddr structures.

   Returns the full on-the-wire length of the header (HAPROXY_V2_HDRLEN plus the
   advertised address length) when 'buf' begins with a syntactically valid v2
   header of which at least HAPROXY_V2_HDRLEN bytes are present, so the caller
   can account for / drain every header byte even when the trailing TLVs were
   not buffered. Returns 0 when 'buf' is not a v2 header (signature or version
   mismatch) or fewer than HAPROXY_V2_HDRLEN bytes are available.
*/
static int haproxy_v2(const unsigned char *buf, int buflen,
                      struct sockaddr_storage *src, struct sockaddr_storage *dst){
    unsigned advlen;
    int cmd, fam, proto;
    const unsigned char *a;

    if(src) src->ss_family = AF_UNSPEC;
    if(dst) dst->ss_family = AF_UNSPEC;

    if(!buf || buflen < HAPROXY_V2_HDRLEN) return 0;
    if(memcmp(buf, HAPROXY_V2_SIG, HAPROXY_V2_SIGLEN)) return 0;
    if((buf[12] & 0xF0) != 0x20) return 0;          /* version field must be 2 */

    cmd   = buf[12] & 0x0F;                          /* 0 = LOCAL, 1 = PROXY */
    fam   = buf[13] >> 4;                            /* 1 = INET, 2 = INET6 */
    proto = buf[13] & 0x0F;                          /* 1 = STREAM, 2 = DGRAM */
    advlen = ((unsigned)buf[14] << 8) | (unsigned)buf[15];
    a = buf + HAPROXY_V2_HDRLEN;

    /* Only the PROXY command carries the connection endpoints; a LOCAL command
       (e.g. a load balancer health check) must fall back to the real socket
       addresses, which the caller achieves by leaving src/dst untouched. */
    if(cmd == 1 && (proto == 1 || proto == 2)){
        if(fam == 1 && advlen >= 12 && buflen >= HAPROXY_V2_HDRLEN + 12){
            struct sockaddr_in s, d;
            memset(&s, 0, sizeof(s));
            memset(&d, 0, sizeof(d));
            s.sin_family = d.sin_family = AF_INET;
            memcpy(&s.sin_addr, a + 0,  4);          /* source (client) addr */
            memcpy(&d.sin_addr, a + 4,  4);          /* destination addr     */
            memcpy(&s.sin_port, a + 8,  2);          /* source port          */
            memcpy(&d.sin_port, a + 10, 2);          /* destination port     */
            if(src) memcpy(src, &s, sizeof(s));
            if(dst) memcpy(dst, &d, sizeof(d));
        }
        else if(fam == 2 && advlen >= 36 && buflen >= HAPROXY_V2_HDRLEN + 36){
            struct sockaddr_in6 s, d;
            memset(&s, 0, sizeof(s));
            memset(&d, 0, sizeof(d));
            s.sin6_family = d.sin6_family = AF_INET6;
            memcpy(&s.sin6_addr, a + 0,  16);        /* source (client) addr */
            memcpy(&d.sin6_addr, a + 16, 16);        /* destination addr     */
            memcpy(&s.sin6_port, a + 32, 2);         /* source port          */
            memcpy(&d.sin6_port, a + 34, 2);         /* destination port     */
            if(src) memcpy(src, &s, sizeof(s));
            if(dst) memcpy(dst, &d, sizeof(d));
        }
    }
    return (int)(HAPROXY_V2_HDRLEN + advlen);
}

#endif
