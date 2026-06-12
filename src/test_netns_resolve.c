/*
 * Standalone test for resolve_netns_path() — the helper that maps
 * bare namespace names to /var/run/netns/<NAME> (ip-netns convention)
 * while still accepting absolute paths.
 *
 * Build:
 *   gcc -Wall -Wextra -o test_netns_resolve src/test_netns_resolve.c
 * Run:
 *   ./test_netns_resolve
 *
 * No root, no real namespaces, no Linux required — only the path
 * resolution logic is exercised.
 */

#include <stdio.h>
#include <stdlib.h>
#include <string.h>

/* ---- begin resolve_netns_path (mirror of src/proxymain.c) ---- */

#define NETNS_RUN_DIR     "/var/run/netns/"
#define NETNS_RUN_DIR_LEN 15

#ifndef NETNS_MAX_NAME_LEN
#define NETNS_MAX_NAME_LEN 255
#endif

static char *resolve_netns_path(const char *name) {
	/* Absolute path: use as-is (backward compatible) */
	if(name[0] == '/') return strdup(name);

	/* Validate bare name: non-empty, no '/', no '..', bounded length */
	if(name[0] == '\0') return NULL;
	if(strchr(name, '/')) return NULL;
	if(strstr(name, "..")) return NULL;
	{
		size_t len = strlen(name);
		size_t pathlen;
		char *path;
		if(len > NETNS_MAX_NAME_LEN) return NULL;
		pathlen = NETNS_RUN_DIR_LEN + len + 1;
		path = malloc(pathlen);
		if(!path) return NULL;
		memcpy(path, NETNS_RUN_DIR, NETNS_RUN_DIR_LEN);
		memcpy(path + NETNS_RUN_DIR_LEN, name, len + 1);
		return path;
	}
}

/* ---- end resolve_netns_path ---- */

static int tests_run    = 0;
static int tests_passed = 0;

static void check(const char *desc, const char *input,
		  const char *expected)
{
	char *result = resolve_netns_path(input);
	int ok;

	tests_run++;
	if (expected == NULL)
		ok = (result == NULL);
	else
		ok = (result != NULL && strcmp(result, expected) == 0);

	printf("  %-40s %s\n", desc, ok ? "PASS" : "FAIL");
	if (!ok) {
		printf("      input:    \"%s\"\n", input);
		printf("      expected: %s\n",
		       expected ? expected : "(null)");
		printf("      got:      %s\n",
		       result ? result : "(null)");
	}
	if (result) free(result);
	if (ok) tests_passed++;
}

int main(void)
{
	char long_name[NETNS_MAX_NAME_LEN + 100];

	printf("resolve_netns_path() tests\n");
	printf("==========================\n");

	/* --- absolute paths (backward compatibility) --- */
	check("absolute path /var/run/netns/foo",
	      "/var/run/netns/foo", "/var/run/netns/foo");
	check("absolute path /proc/123/ns/net",
	      "/proc/123/ns/net", "/proc/123/ns/net");
	check("absolute path /custom/location",
	      "/custom/location", "/custom/location");
	check("just a slash",
	      "/", "/");

	/* --- bare names (new short-hand) --- */
	check("bare name 'myns'",
	      "myns", "/var/run/netns/myns");
	check("bare name with dash/underscore/dot",
	      "foo-bar_baz.1", "/var/run/netns/foo-bar_baz.1");
	check("single character name",
	      "a", "/var/run/netns/a");
	check("numeric name",
	      "42", "/var/run/netns/42");

	/* --- validation failures --- */
	check("empty string → NULL",
	      "", NULL);
	check("contains slash 'a/b' → NULL",
	      "a/b", NULL);
	check("contains '..' → NULL",
	      "../etc", NULL);
	check("middle '..' → NULL",
	      "foo..bar", NULL);

	/* name exceeding NETNS_MAX_NAME_LEN */
	memset(long_name, 'x', sizeof(long_name) - 1);
	long_name[sizeof(long_name) - 1] = '\0';
	check("name too long → NULL",
	      long_name, NULL);

	/* exactly NETNS_MAX_NAME_LEN should succeed */
	memset(long_name, 'y', NETNS_MAX_NAME_LEN);
	long_name[NETNS_MAX_NAME_LEN] = '\0';
	{
		char expected[NETNS_RUN_DIR_LEN + NETNS_MAX_NAME_LEN + 1];
		memcpy(expected, NETNS_RUN_DIR, NETNS_RUN_DIR_LEN);
		memset(expected + NETNS_RUN_DIR_LEN, 'y',
		       NETNS_MAX_NAME_LEN);
		expected[NETNS_RUN_DIR_LEN + NETNS_MAX_NAME_LEN] = '\0';
		check("name at max length → OK",
		      long_name, expected);
	}

	printf("==========================\n");
	printf("Result: %d / %d passed\n", tests_passed, tests_run);
	return (tests_passed == tests_run) ? 0 : 1;
}
