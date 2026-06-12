/*
   3APA3A simplest proxy server
   (c) 2002-2026 by Vladimir Dubrovin <vlad@3proxy.org>

   please read License Agreement

   Stand-alone verification of the connect-username escape parsing used by
   ftppr(8) and pop3p(8).  It exercises ce_split() from connescape.h with no
   sockets, DNS or running FTP/POP3 server, so the splitting rules can be
   checked in complete isolation.

   Build and run:
       cc -Wall -o connescape_test connescape_test.c && ./connescape_test
   Exit status is 0 when every case passes, 1 otherwise.
*/

#include <stdio.h>
#include <string.h>

#include "connescape.h"

static int failures = 0;
static int total = 0;

static const char *S(const char *p){ return p ? p : "(null)"; }

static int eq(const char *a, const char *b){
	if(!a && !b) return 1;
	if(!a || !b) return 0;
	return strcmp(a, b) == 0;
}

/* Run one split and compare every field against the expectation. */
static void check(const char *spec, char delim, int extpasswd, int needuser,
		const char *puser, const char *ppass, const char *user,
		const char *pass, const char *host){
	char work[512];
	struct connspec cs;
	int ok;

	total++;
	strncpy(work, spec, sizeof(work) - 1);
	work[sizeof(work) - 1] = 0;
	ce_split(work, delim, extpasswd, needuser, &cs);

	ok = eq(cs.puser, puser) && eq(cs.ppass, ppass) && eq(cs.user, user)
		&& eq(cs.pass, pass) && eq(cs.host, host);

	if(!ok){
		failures++;
		printf("FAIL: \"%s\" (delim '%c' extpasswd=%d needuser=%d)\n",
			spec, delim, extpasswd, needuser);
		printf("      puser  exp %-18s got %s\n", S(puser), S(cs.puser));
		printf("      ppass  exp %-18s got %s\n", S(ppass), S(cs.ppass));
		printf("      user   exp %-18s got %s\n", S(user),  S(cs.user));
		printf("      pass   exp %-18s got %s\n", S(pass),  S(cs.pass));
		printf("      host   exp %-18s got %s\n", S(host),  S(cs.host));
	} else {
		printf("ok  : %s\n", spec);
	}
}

int main(void){
	/* ----- legacy specs (no backslash) parse exactly as before ----- */
	check("user@host",              '@', 0, 0, NULL, NULL, "user",             NULL,   "host");
	check("john@example.com@host",  '@', 0, 0, NULL, NULL, "john@example.com", NULL,   "host"); /* last '@' splits */
	check("user",                   '@', 0, 0, NULL, NULL, "user",             NULL,   NULL);   /* default host */
	check("user:pass@host",         '@', 1, 0, NULL, NULL, "user",             "pass", "host"); /* extpasswd on */
	check("user:keep@host",         '@', 0, 0, NULL, NULL, "user:keep",        NULL,   "host"); /* extpasswd off: ':' kept */
	check("pu:pp:realuser@host",    '@', 0, 1, "pu", "pp", "realuser",         NULL,   "host"); /* parent creds */
	check("u@127.0.0.1:2121",       '@', 0, 0, NULL, NULL, "u",                NULL,   "127.0.0.1:2121"); /* host:port raw */
	check("user@name#host",         '#', 0, 0, NULL, NULL, "user@name",        NULL,   "host"); /* configurable delim */

	/* ----- escaped specs: '@' and ':' made literal in the credentials ----- */
	check("john\\@example.com@host",       '@', 0, 0, NULL, NULL, "john@example.com", NULL, "host");
	check("john\\@example.com",            '@', 0, 0, NULL, NULL, "john@example.com", NULL, NULL); /* default host */
	check("user\\:name@host",              '@', 0, 1, NULL, NULL, "user:name",        NULL, "host"); /* escaped ':' not parent sep */
	check("user\\:name@host",              '@', 0, 0, NULL, NULL, "user:name",        NULL, "host");
	check("pu:pp:tar\\@get@host",          '@', 0, 1, "pu", "pp", "tar@get",          NULL, "host");
	check("user:p\\:ss@host",              '@', 1, 0, NULL, NULL, "user",             "p:ss", "host"); /* escaped ':' in password */
	check("a\\\\b@host",                   '@', 0, 0, NULL, NULL, "a\\b",             NULL, "host"); /* literal backslash */
	check("a\\@b@c@d",                     '@', 0, 0, NULL, NULL, "a@b@c",            NULL, "d");    /* escaped + real '@' */
	check("p\\:u:p\\@p:re\\:al@h",         '@', 0, 1, "p:u", "p@p", "re:al",          NULL, "h");    /* escapes in every field */
	check("user\\@host\\:2121@real.srv",   '@', 0, 0, NULL, NULL, "user@host:2121",   NULL, "real.srv");

	/* ----- empty target username is reported as an error ----- */
	{
		char w[64];
		struct connspec cs;
		total++;
		strcpy(w, "@host");
		if(ce_split(w, '@', 0, 0, &cs) == 0 || (cs.user && *cs.user)){
			failures++;
			printf("FAIL: empty target user not flagged for \"@host\"\n");
		} else {
			printf("ok  : empty target user flagged as error\n");
		}
	}

	printf("\n%d/%d cases passed\n", total - failures, total);
	return failures ? 1 : 0;
}
