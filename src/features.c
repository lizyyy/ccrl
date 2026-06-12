/*
   3proxy feature reporting
   (c) 2002-2026 by Vladimir Dubrovin <vlad@3proxy.org>

   please read License Agreement

*/

#include "proxy.h"
#include "features.h"

#ifdef WITH_SSL
#include <openssl/opensslv.h>
#endif

#ifdef WITH_PCRE
#define PCRE2_CODE_UNIT_WIDTH 8
#include <pcre2.h>
#endif


void print_features(void) {

	printf("%s (%s)\n", VERSION, BUILDDATE[0] ? BUILDDATE : "unknown build date");

#ifdef WITH_SSL
	printf("+openssl");
# ifdef OPENSSL_VERSION_TEXT
	printf(" (%s)", OPENSSL_VERSION_TEXT);
# endif
	printf("\n");
#else
	printf("-openssl\n");
#endif

#ifdef WITH_PCRE
	printf("+pcre2");
# ifdef PCRE2_VERSION
	printf(" (%s)", PCRE2_VERSION);
# endif
	printf("\n");
#else
	printf("-pcre2\n");
#endif

#ifndef NOPLUGINS
	printf("+plugins\n");
#else
	printf("-plugins\n");
#endif

#ifdef WITH_UN
	printf("+unix_sockets\n");
#else
	printf("-unix_sockets\n");
#endif

#ifdef WITH_NETFILTER
	printf("+netfilter\n");
#else
	printf("-netfilter\n");
#endif

#ifdef WITHSPLICE
	printf("+splice\n");
#else
	printf("-splice\n");
#endif

#ifdef WITH_POLL
	printf("+poll\n");
#else
	printf("-poll\n");
#endif

#ifdef WITH_ODBC
	printf("+odbc\n");
#else
	printf("-odbc\n");
#endif

#ifndef NOIPV6
	printf("+ipv6\n");
#else
	printf("-ipv6\n");
#endif

#ifndef NORADIUS
	printf("+radius\n");
#else
	printf("-radius\n");
#endif

}
