/*
   3APA3A simplest proxy server
   (c) 2002-2026 by Vladimir Dubrovin <vlad@3proxy.org>

   please read License Agreement

   Backslash escaping for the connect-username spec used by ftppr/pop3p:

       [parentuser:parentpass:]user[:pass]@host[:port]

   FTP/POP3 logins frequently contain '@' and ':', which collide with the
   separators above.  A backslash makes the following character literal so
   the target username, password and host can be split without ambiguity:

       \@   literal '@'        \:   literal ':'        \\   literal '\'

   The code below is intentionally free of any dependency on sockets, DNS,
   global configuration or struct clientparam, so the parsing rules can be
   verified in isolation (see connescape_test.c).  Specs that contain no
   backslash are split exactly like the historical parser, so the escape
   syntax is fully backward compatible.
*/

#ifndef CONNESCAPE_H
#define CONNESCAPE_H

#include <string.h>

struct connspec {
	char *puser;	/* parent/proxy username, or NULL			*/
	char *ppass;	/* parent/proxy password, or NULL			*/
	char *user;	/* target username (points into work buffer)		*/
	char *pass;	/* target password, or NULL				*/
	char *host;	/* host[:port] (raw, never unescaped), or NULL		*/
};

/* First unescaped occurrence of c in s, or NULL. A backslash escapes the
   next character (including another backslash), so an escaped c is skipped. */
static char *ce_find_unescaped(char *s, char c){
	for(; *s; s++){
		if(*s == '\\'){ if(s[1]) s++; continue; }
		if(*s == c) return s;
	}
	return NULL;
}

/* Last unescaped occurrence of c in s, or NULL. Mirrors the historical
   "split at the last '@'" behaviour, but skips escaped characters. */
static char *ce_find_last_unescaped(char *s, char c){
	char *last = NULL;
	for(; *s; s++){
		if(*s == '\\'){ if(s[1]) s++; continue; }
		if(*s == c) last = s;
	}
	return last;
}

/* Unescape s in place: "\x" becomes "x" for any x. A trailing lone
   backslash has nothing to escape and is kept verbatim. */
static void ce_unescape(char *s){
	char *d = s;
	for(; *s; s++){
		if(*s == '\\' && s[1]) s++;
		*d++ = *s;
	}
	*d = 0;
}

/*
   Split the writable spec held in `work` into its fields.

     delim     credentials/host separator (conf.delimchar, usually '@')
     extpasswd non-zero if a ':' inside the target separates user:pass
     needuser  non-zero if a leading parentuser:parentpass: may be present

   Only the credential fields are unescaped; `host` is returned raw so that
   the caller can hand it to the existing hostname/port/IPv6 parser unchanged.
   Returns 0 on success, non-zero if the resulting target username is empty.
*/
static int ce_split(char *work, char delim, int extpasswd, int needuser,
		struct connspec *out){
	char *sb, *c1, *c2, *c3, *cred;

	memset(out, 0, sizeof(*out));

	/* Separate credentials from host at the last unescaped delimiter. */
	sb = ce_find_last_unescaped(work, delim);
	if(sb){
		*sb = 0;
		out->host = sb + 1;
	}
	cred = work;

	/* Optional parent (proxy) credentials: parentuser:parentpass:realuser.
	   This matches parseusername(): with extpasswd a third colon is needed,
	   otherwise two are enough, and only when the proxy expects a username. */
	c1 = ce_find_unescaped(cred, ':');
	c2 = c1 ? ce_find_unescaped(c1 + 1, ':') : NULL;
	c3 = c2 ? ce_find_unescaped(c2 + 1, ':') : NULL;
	if(needuser && c1 && c2 && (!extpasswd || c3)){
		*c1 = 0;
		*c2 = 0;
		if(c1[1]) out->ppass = c1 + 1;	/* between colon 1 and colon 2	*/
		if(*cred) out->puser = cred;	/* before colon 1		*/
		cred = c2 + 1;			/* target part after colon 2	*/
	}

	/* Optional target password: user:pass (only if the caller wants it). */
	if(extpasswd){
		char *cp = ce_find_unescaped(cred, ':');
		if(cp){
			*cp = 0;
			out->pass = cp + 1;
		}
	}

	out->user = cred;

	ce_unescape(out->user);
	if(out->pass)  ce_unescape(out->pass);
	if(out->puser) ce_unescape(out->puser);
	if(out->ppass) ce_unescape(out->ppass);

	return (out->user && *out->user) ? 0 : 1;
}

#endif
