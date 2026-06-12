/*
   Standalone parser test for resolvenetnspath() in src/netns.h.

   This exercises only the pure name->path resolution logic, so it needs no
   root privileges, no Linux, and no namespaces. It is intentionally NOT part
   of the normal build (it lives outside src/ and has its own main()).

   Build and run (works on any platform, including macOS, as a non-root user):

       cc -Wall -o /tmp/netns_test tests/netns_test.c && /tmp/netns_test

   Exit status is 0 when every case passes, 1 otherwise.
*/

#include <stdio.h>
#include <string.h>

#include "../src/netns.h"

static int failures = 0;

/* Expect success and an exact resolved path. */
static void expect_ok(const char *desc, const char *in, const char *want)
{
	char buf[256];
	int rc = resolvenetnspath(in, buf, sizeof(buf));
	if(rc == 0 && strcmp(buf, want) == 0) {
		printf("PASS  %s\n", desc);
	} else {
		printf("FAIL  %s (rc=%d, got=\"%s\", want=\"%s\")\n",
			desc, rc, rc == 0 ? buf : "<n/a>", want);
		failures++;
	}
}

/* Expect rejection (non-zero return) using a generous buffer. */
static void expect_bad(const char *desc, const char *in)
{
	char buf[256];
	int rc = resolvenetnspath(in, buf, sizeof(buf));
	if(rc != 0) {
		printf("PASS  %s\n", desc);
	} else {
		printf("FAIL  %s (expected rejection, got=\"%s\")\n", desc, buf);
		failures++;
	}
}

/* Expect rejection because the result does not fit the buffer. */
static void expect_overflow(const char *desc, const char *in, size_t buflen)
{
	char buf[256];
	int rc;
	if(buflen > sizeof(buf)) buflen = sizeof(buf);
	rc = resolvenetnspath(in, buf, buflen);
	if(rc != 0) {
		printf("PASS  %s\n", desc);
	} else {
		printf("FAIL  %s (expected overflow rejection)\n", desc);
		failures++;
	}
}

int main(void)
{
	/* name form -> /var/run/netns/<name> */
	expect_ok("plain name maps under /var/run/netns/",
		"myns", "/var/run/netns/myns");
	expect_ok("name with dots/dashes",
		"ns-1.test", "/var/run/netns/ns-1.test");

	/* path form (contains '/') passes through verbatim */
	expect_ok("absolute netns path passthrough",
		"/var/run/netns/myns", "/var/run/netns/myns");
	expect_ok("proc ns path passthrough",
		"/proc/123/ns/net", "/proc/123/ns/net");
	expect_ok("relative path passthrough",
		"./rel", "./rel");

	/* invalid name forms are rejected */
	expect_bad("empty string rejected", "");
	expect_bad("single dot rejected", ".");
	expect_bad("double dot rejected", "..");
	expect_bad("NULL rejected", NULL);

	/* buffer too small is rejected (no truncation) */
	expect_overflow("name overflow rejected", "myns", 5);
	expect_overflow("path overflow rejected", "/proc/123/ns/net", 4);

	if(failures) {
		printf("\n%d test(s) FAILED\n", failures);
		return 1;
	}
	printf("\nAll tests passed\n");
	return 0;
}
