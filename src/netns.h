/*
   3APA3A simplest proxy server
   (c) 2002-2026 by Vladimir Dubrovin <vlad@3proxy.org>

   please read License Agreement

*/

#ifndef _3PROXY_NETNS_H_
#define _3PROXY_NETNS_H_

#include <string.h>
#include <stddef.h>

/* Directory where "ip netns" keeps its named network namespaces. */
#define NETNS_RUN_DIR "/var/run/netns/"

/*
 * Resolve a network-namespace reference into a filesystem path.
 *
 *   - If 'ref' contains a '/', it is treated as a path and copied verbatim
 *     (e.g. "/var/run/netns/myns", "/proc/PID/ns/net", "./relative").
 *   - Otherwise 'ref' is treated as an "ip netns" name and mapped to
 *     NETNS_RUN_DIR "<name>" (e.g. "myns" -> "/var/run/netns/myns").
 *
 * The name form is validated: it must be non-empty and not "." or "..". A name
 * can never contain '/' (such input is handled as a path above), so the name
 * form cannot be used for path traversal.
 *
 * On success the NUL-terminated resolved path is written to 'buf' and 0 is
 * returned. On invalid input (NULL, empty/"."/".." name) or when the result
 * does not fit 'buf', a non-zero value is returned and 'buf' is left
 * unspecified.
 *
 * This is a pure function (no syscalls), so the parsing logic can be unit
 * tested on any platform without root privileges.
 */
static inline int resolvenetnspath(const char *ref, char *buf, size_t buflen)
{
	size_t reflen;

	if(!ref || !buf || !buflen) return 1;

	if(strchr(ref, '/')) {
		/* explicit path: use as-is */
		reflen = strlen(ref);
		if(reflen + 1 > buflen) return 1;
		memcpy(buf, ref, reflen + 1);
		return 0;
	}

	/* "ip netns" name: validate, then map to NETNS_RUN_DIR "<name>" */
	if(!*ref) return 1;
	if(!strcmp(ref, ".") || !strcmp(ref, "..")) return 1;

	reflen = strlen(ref);
	if((sizeof(NETNS_RUN_DIR) - 1) + reflen + 1 > buflen) return 1;
	memcpy(buf, NETNS_RUN_DIR, sizeof(NETNS_RUN_DIR) - 1);
	memcpy(buf + (sizeof(NETNS_RUN_DIR) - 1), ref, reflen + 1);
	return 0;
}

#endif
