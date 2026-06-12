/*
 * Test suite for 3proxy ACL hostname matching
 * Covers: exact, prefix(*), suffix(*), substring(*...*) x case-insensitive/case-sensitive
 *
 * Compile: gcc -o test_acl_hostname test_acl_hostname.c
 * Run:     ./test_acl_hostname
 */

#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <strings.h>

#define MATCHBEGIN 1
#define MATCHEND   2
#define MATCHCASE  4

static int tests_run = 0;
static int tests_failed = 0;

/*
 * Replicates the hostname matching logic from src/acl.c ACLmatches().
 * Returns 1 if hostname matches the pattern with the given matchtype, 0 otherwise.
 */
static int hostname_matches(const char *hostname, const char *pattern, int matchtype)
{
	int cs = matchtype & MATCHCASE;
	int wtype = matchtype & (MATCHBEGIN | MATCHEND);
	int lname, lhost;

	switch (wtype) {
	case 0: /* substring: *pattern* */
		if (cs) {
			return strstr(hostname, pattern) != NULL;
		} else {
			return strcasestr(hostname, pattern) != NULL;
		}

	case 1: /* prefix: pattern* */
		if (cs) {
			return strncmp(hostname, pattern, strlen(pattern)) == 0;
		} else {
			return strncasecmp(hostname, pattern, strlen(pattern)) == 0;
		}

	case 2: /* suffix: *pattern */
		lname = strlen(pattern);
		lhost = strlen(hostname);
		if (lhost < lname) return 0;
		if (cs) {
			return strncmp(hostname + (lhost - lname), pattern, lname) == 0;
		} else {
			return strncasecmp(hostname + (lhost - lname), pattern, lname) == 0;
		}

	default: /* exact match (matchtype & 3 == 3) */
		if (cs) {
			return strcmp(hostname, pattern) == 0;
		} else {
			return strcasecmp(hostname, pattern) == 0;
		}
	}
}

static void check(const char *desc, int expected, int actual)
{
	tests_run++;
	if (expected != actual) {
		tests_failed++;
		printf("FAIL: %s  (expected %d, got %d)\n", desc, expected, actual);
	} else {
		printf("PASS: %s\n", desc);
	}
}

/*
 * Simulates the config parsing of hostname patterns from conf.c make_ace().
 * Parses a raw pattern string (e.g., "!*badSite.com") into a cleaned pattern
 * and a matchtype value, just as make_ace() does.
 */
static int parse_pattern(const char *raw, char *out, int outsize)
{
	int matchtype = 3;
	int len;
	const char *p = raw;

	if (*p == '!') {
		matchtype |= MATCHCASE;
		p++;
	}
	len = strlen(p);
	if (len > 0 && p[len - 1] == '*') {
		len--;
		matchtype ^= MATCHEND;
	}
	if (len > 0 && p[0] == '*') {
		p++;
		len--;
		matchtype ^= MATCHBEGIN;
	}
	if (len >= outsize) len = outsize - 1;
	memcpy(out, p, len);
	out[len] = '\0';
	return matchtype;
}

int main(void)
{
	char pat[256];
	int mt;

	printf("=== Exact match (case-insensitive, default) ===\n");
	mt = parse_pattern("example.com", pat, sizeof(pat));
	check("exact ci: same case matches",    1, hostname_matches("example.com",    pat, mt));
	check("exact ci: upper matches lower",  1, hostname_matches("EXAMPLE.COM",    pat, mt));
	check("exact ci: mixed case matches",   1, hostname_matches("Example.Com",    pat, mt));
	check("exact ci: different host fails", 0, hostname_matches("other.com",      pat, mt));

	printf("\n=== Exact match (case-sensitive, ! prefix) ===\n");
	mt = parse_pattern("!Example.COM", pat, sizeof(pat));
	check("exact cs: exact case matches",   1, hostname_matches("Example.COM",    pat, mt));
	check("exact cs: lowercase fails",      0, hostname_matches("example.com",    pat, mt));
	check("exact cs: uppercase fails",      0, hostname_matches("EXAMPLE.COM",    pat, mt));
	check("exact cs: mixed case fails",     0, hostname_matches("Example.com",    pat, mt));

	printf("\n=== Prefix wildcard (case-insensitive) ===\n");
	mt = parse_pattern("api.gateway*", pat, sizeof(pat));
	check("prefix ci: exact prefix matches",   1, hostname_matches("api.gateway.internal", pat, mt));
	check("prefix ci: upper case matches",     1, hostname_matches("API.GATEWAY.internal", pat, mt));
	check("prefix ci: mixed case matches",     1, hostname_matches("Api.Gateway.Internal", pat, mt));
	check("prefix ci: wrong prefix fails",     0, hostname_matches("web.gateway.internal", pat, mt));

	printf("\n=== Prefix wildcard (case-sensitive) ===\n");
	mt = parse_pattern("!Api.Gateway*", pat, sizeof(pat));
	check("prefix cs: exact case matches",     1, hostname_matches("Api.Gateway.Internal", pat, mt));
	check("prefix cs: lowercase fails",        0, hostname_matches("api.gateway.internal", pat, mt));
	check("prefix cs: uppercase fails",        0, hostname_matches("API.GATEWAY.INTERNAL", pat, mt));
	check("prefix cs: wrong prefix fails",     0, hostname_matches("Web.Gateway.Internal", pat, mt));

	printf("\n=== Suffix wildcard (case-insensitive) ===\n");
	mt = parse_pattern("*badsite.com", pat, sizeof(pat));
	check("suffix ci: exact suffix matches",   1, hostname_matches("evil.badsite.com",   pat, mt));
	check("suffix ci: upper case matches",     1, hostname_matches("EVIL.BADSITE.COM",   pat, mt));
	check("suffix ci: mixed case matches",     1, hostname_matches("Evil.BadSite.Com",   pat, mt));
	check("suffix ci: wrong suffix fails",     0, hostname_matches("evil.goodsite.com",  pat, mt));

	printf("\n=== Suffix wildcard (case-sensitive) ===\n");
	mt = parse_pattern("!*BadSite.COM", pat, sizeof(pat));
	check("suffix cs: exact case matches",     1, hostname_matches("evil.BadSite.COM",   pat, mt));
	check("suffix cs: lowercase fails",        0, hostname_matches("evil.badsite.com",   pat, mt));
	check("suffix cs: uppercase fails",        0, hostname_matches("EVIL.BADSITE.COM",   pat, mt));
	check("suffix cs: wrong suffix fails",     0, hostname_matches("evil.GoodSite.COM",  pat, mt));

	printf("\n=== Substring wildcard (case-insensitive) ===\n");
	mt = parse_pattern("*badcontent*", pat, sizeof(pat));
	check("substr ci: substring matches",      1, hostname_matches("site.badcontent.org",  pat, mt));
	check("substr ci: upper case matches",     1, hostname_matches("SITE.BADCONTENT.ORG",  pat, mt));
	check("substr ci: mixed case matches",     1, hostname_matches("Site.BadContent.Org",  pat, mt));
	check("substr ci: no substring fails",     0, hostname_matches("site.goodcontent.org", pat, mt));

	printf("\n=== Substring wildcard (case-sensitive) ===\n");
	mt = parse_pattern("!*BadContent*", pat, sizeof(pat));
	check("substr cs: exact case matches",     1, hostname_matches("site.BadContent.org",  pat, mt));
	check("substr cs: lowercase fails",        0, hostname_matches("site.badcontent.org",  pat, mt));
	check("substr cs: uppercase fails",        0, hostname_matches("SITE.BADCONTENT.ORG",  pat, mt));
	check("substr cs: no substring fails",     0, hostname_matches("site.GoodContent.org", pat, mt));

	printf("\n=== Edge cases ===\n");
	/* Case-sensitive exact match with gateway-like identifiers */
	mt = parse_pattern("!GatewayA", pat, sizeof(pat));
	check("edge cs: GatewayA matches",         1, hostname_matches("GatewayA",           pat, mt));
	check("edge cs: gatewaya fails",           0, hostname_matches("gatewaya",           pat, mt));
	check("edge cs: GATEWAYA fails",           0, hostname_matches("GATEWAYA",           pat, mt));

	/* Case-insensitive exact match with gateway-like identifiers */
	mt = parse_pattern("GatewayA", pat, sizeof(pat));
	check("edge ci: GatewayA matches",         1, hostname_matches("GatewayA",           pat, mt));
	check("edge ci: gatewaya matches",         1, hostname_matches("gatewaya",           pat, mt));
	check("edge ci: GATEWAYA matches",         1, hostname_matches("GATEWAYA",           pat, mt));

	/* Wildcard with only ! prefix */
	mt = parse_pattern("!*", pat, sizeof(pat));
	check("edge cs: !* matches anything",      1, hostname_matches("Any.Host.Name",      pat, mt));

	/* Verify parse_pattern produces correct matchtype bits */
	printf("\n=== Matchtype bit verification ===\n");
	mt = parse_pattern("example.com", pat, sizeof(pat));
	check("parse: exact ci matchtype=3",      1, mt == 3);

	mt = parse_pattern("!example.com", pat, sizeof(pat));
	check("parse: exact cs matchtype=7",       1, mt == (3 | MATCHCASE));

	mt = parse_pattern("*example.com", pat, sizeof(pat));
	check("parse: suffix ci matchtype=2",      1, mt == 2);

	mt = parse_pattern("!*example.com", pat, sizeof(pat));
	check("parse: suffix cs matchtype=6",      1, mt == (2 | MATCHCASE));

	mt = parse_pattern("example.com*", pat, sizeof(pat));
	check("parse: prefix ci matchtype=1",      1, mt == 1);

	mt = parse_pattern("!example.com*", pat, sizeof(pat));
	check("parse: prefix cs matchtype=5",      1, mt == (1 | MATCHCASE));

	mt = parse_pattern("*example*", pat, sizeof(pat));
	check("parse: substr ci matchtype=0",      1, mt == 0);

	mt = parse_pattern("!*example*", pat, sizeof(pat));
	check("parse: substr cs matchtype=4",      1, mt == MATCHCASE);

	printf("\n=== Results: %d/%d passed ===\n", tests_run - tests_failed, tests_run);
	return tests_failed ? 1 : 0;
}
