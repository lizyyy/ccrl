package org.altbeacon.beacon.utils;

import java.net.MalformedURLException;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.Iterator;
import java.util.List;
import java.util.regex.Matcher;
import java.util.regex.Pattern;

/**
 * Compresses and decompresses URLs for Eddystone-URL BLE beacons (also known as
 * the Physical Web). Eddystone URL frames encode a URL into a compact binary
 * representation defined by the
 * <a href="https://github.com/google/eddystone/tree/master/eddystone-url">Eddystone URL specification</a>.
 * This class implements that encoding so that a URL string can be packed into
 * a short byte array for broadcast, and later restored to its original string
 * form on the receiving side.
 *
 * <h3>Supported URL schemes</h3>
 * <p>The URL <b>must</b> begin with one of the following scheme prefixes
 * (case-insensitive):
 * <ul>
 *   <li>{@code http://www.}  &rarr; encoded as a single byte {@code 0x00}</li>
 *   <li>{@code https://www.} &rarr; encoded as a single byte {@code 0x01}</li>
 *   <li>{@code http://}      &rarr; encoded as a single byte {@code 0x02}</li>
 *   <li>{@code https://}     &rarr; encoded as a single byte {@code 0x03}</li>
 * </ul>
 *
 * <h3>Top-level domains compressed to a single byte</h3>
 * <p>Seven TLDs are recognized and encoded as a single byte instead of their
 * literal text. When the TLD is immediately followed by a path (i.e. a
 * {@code /}), the "TLD + slash" code is used; otherwise the bare TLD code is
 * used:
 * <table>
 *   <tr><th>TLD</th><th>Byte (no path)</th><th>TLD + {@code /}</th><th>Byte</th></tr>
 *   <tr><td>{@code .com}  </td><td>{@code 0x07}</td><td>{@code .com/}  </td><td>{@code 0x00}</td></tr>
 *   <tr><td>{@code .org}  </td><td>{@code 0x08}</td><td>{@code .org/}  </td><td>{@code 0x01}</td></tr>
 *   <tr><td>{@code .edu}  </td><td>{@code 0x09}</td><td>{@code .edu/}  </td><td>{@code 0x02}</td></tr>
 *   <tr><td>{@code .net}  </td><td>{@code 0x0a}</td><td>{@code .net/}  </td><td>{@code 0x03}</td></tr>
 *   <tr><td>{@code .info} </td><td>{@code 0x0b}</td><td>{@code .info/} </td><td>{@code 0x04}</td></tr>
 *   <tr><td>{@code .biz}  </td><td>{@code 0x0c}</td><td>{@code .biz/}  </td><td>{@code 0x05}</td></tr>
 *   <tr><td>{@code .gov}  </td><td>{@code 0x0d}</td><td>{@code .gov/}  </td><td>{@code 0x06}</td></tr>
 * </table>
 * <p>TLDs not listed above (e.g. {@code .io}, {@code .co}, {@code .ca}) are
 * <b>not</b> compressed; they are written as literal bytes in the output.
 *
 * <h3>Case handling</h3>
 * <ul>
 *   <li>The scheme ({@code http}/{@code https}) and the optional {@code www.}
 *       prefix are matched case-insensitively (e.g. {@code HTTPS://WWW.} is
 *       accepted).</li>
 *   <li>The hostname (domain labels) is <b>folded to lower-case</b> in the
 *       compressed output, regardless of the original casing.</li>
 *   <li>The path component is <b>case-sensitive</b> and is stored as-is,
 *       preserving the original character casing. For example,
 *       {@code http://goo.gl/C2HC48} keeps the upper-case letters in
 *       {@code C2HC48}.</li>
 * </ul>
 *
 * <h3>When {@link java.net.MalformedURLException} is thrown</h3>
 * <ul>
 *   <li>The input string is {@code null}.</li>
 *   <li>The input does not start with {@code http://} or {@code https://}
 *       (case-insensitive).</li>
 *   <li>The input cannot be parsed as a valid URL by the internal regex
 *       (for example, an empty string or a completely malformed value).</li>
 * </ul>
 *
 * <h3>Usage example</h3>
 * <pre>{@code
 * try {
 *     // Compress a URL into Eddystone binary format
 *     byte[] compressed = UrlBeaconUrlCompressor.compress("https://www.example.com/path");
 *
 *     // Decompress back to a URL string
 *     String restored = UrlBeaconUrlCompressor.uncompress(compressed);
 *     // restored == "https://www.example.com/path"
 * } catch (java.net.MalformedURLException e) {
 *     // URL scheme is invalid or input is null
 * }
 * }</pre>
 *
 * @see <a href="https://github.com/google/eddystone/tree/master/eddystone-url">Eddystone URL Specification</a>
 */
public class UrlBeaconUrlCompressor  {

    private static final String EDDYSTONE_URL_REGEX = "^((?i)http|https):\\/\\/((?i)www\\.)?((?:[0-9a-zA-Z_-]+\\.?)+)(/?)([./0-9a-zA-Z_-]*)"; // Break into components
    private static final int EDDYSTONE_URL_PROTOCOL_GROUP = 1;
    private static final int EDDYSTONE_URL_WWW_GROUP      = 2;
    private static final int EDDYSTONE_URL_FQDN_GROUP     = 3;
    private static final int EDDYSTONE_URL_SLASH_GROUP      = 4;
    private static final int EDDYSTONE_URL_PATH_GROUP     = 5;

    private static final String URL_PROTOCOL_HTTP_WWW_DOT  = "http://www.";
    private static final String URL_PROTOCOL_HTTPS_WWW_DOT = "https://www.";
    private static final String URL_PROTOCOL_HTTP  = "http";
    private static final String URL_PROTOCOL_HTTP_COLON_SLASH_SLASH  = "http://";
    private static final String URL_PROTOCOL_HTTPS_COLON_SLASH_SLASH = "https://";
    private static final String URL_HOST_WWW = "www.";
    private static final String URL_TLD_DOT_COM =  ".com";
    private static final String URL_TLD_DOT_ORG =  ".org";
    private static final String URL_TLD_DOT_EDU =  ".edu";
    private static final String URL_TLD_DOT_NET =  ".net";
    private static final String URL_TLD_DOT_INFO = ".info";
    private static final String URL_TLD_DOT_BIZ =  ".biz";
    private static final String URL_TLD_DOT_GOV =  ".gov";
    private static final String URL_TLD_DOT_COM_SLASH =  ".com/";
    private static final String URL_TLD_DOT_ORG_SLASH =  ".org/";
    private static final String URL_TLD_DOT_EDU_SLASH =  ".edu/";
    private static final String URL_TLD_DOT_NET_SLASH =  ".net/";
    private static final String URL_TLD_DOT_INFO_SLASH = ".info/";
    private static final String URL_TLD_DOT_BIZ_SLASH =  ".biz/";
    private static final String URL_TLD_DOT_GOV_SLASH =  ".gov/";

    private static final byte EDDYSTONE_URL_PROTOCOL_HTTP_WWW  = 0x00;
    private static final byte EDDYSTONE_URL_PROTOCOL_HTTPS_WWW = 0x01;
    private static final byte EDDYSTONE_URL_PROTOCOL_HTTP      = 0x02;
    private static final byte EDDYSTONE_URL_PROTOCOL_HTTPS     = 0x03;

    private static final byte EDDYSTONE_URL_COM_SLASH  = 0x00;
    private static final byte EDDYSTONE_URL_ORG_SLASH  = 0x01;
    private static final byte EDDYSTONE_URL_EDU_SLASH  = 0x02;
    private static final byte EDDYSTONE_URL_NET_SLASH  = 0x03;
    private static final byte EDDYSTONE_URL_INFO_SLASH = 0x04;
    private static final byte EDDYSTONE_URL_BIZ_SLASH  = 0x05;
    private static final byte EDDYSTONE_URL_GOV_SLASH  = 0x06;
    private static final byte EDDYSTONE_URL_COM        = 0x07;
    private static final byte EDDYSTONE_URL_ORG        = 0x08;
    private static final byte EDDYSTONE_URL_EDU        = 0x09;
    private static final byte EDDYSTONE_URL_NET        = 0x0a;
    private static final byte EDDYSTONE_URL_INFO       = 0x0b;
    private static final byte EDDYSTONE_URL_BIZ        = 0x0c;
    private static final byte EDDYSTONE_URL_GOV        = 0x0d;

    private static final byte TLD_NOT_ENCODABLE        = (byte) 0xff;

    // Maps from the top level domains (with or without trailing slash)
    // to the associated encoded byte.

    private static class TLDMapEntry {
        public final String tld;
        public final byte encodedByte;

        public TLDMapEntry(String topLevelDomain, byte encodedTLDByte) {
            tld = topLevelDomain;
            encodedByte = encodedTLDByte;
        }
    }

    private static List<TLDMapEntry> tldMap;
    static {
        tldMap = new ArrayList<>();
        tldMap.add(new TLDMapEntry(URL_TLD_DOT_COM_SLASH , EDDYSTONE_URL_COM_SLASH ));
        tldMap.add(new TLDMapEntry(URL_TLD_DOT_ORG_SLASH , EDDYSTONE_URL_ORG_SLASH ));
        tldMap.add(new TLDMapEntry(URL_TLD_DOT_EDU_SLASH , EDDYSTONE_URL_EDU_SLASH ));
        tldMap.add(new TLDMapEntry(URL_TLD_DOT_NET_SLASH , EDDYSTONE_URL_NET_SLASH ));
        tldMap.add(new TLDMapEntry(URL_TLD_DOT_INFO_SLASH, EDDYSTONE_URL_INFO_SLASH));
        tldMap.add(new TLDMapEntry(URL_TLD_DOT_BIZ_SLASH , EDDYSTONE_URL_BIZ_SLASH ));
        tldMap.add(new TLDMapEntry(URL_TLD_DOT_GOV_SLASH , EDDYSTONE_URL_GOV_SLASH ));
        tldMap.add(new TLDMapEntry(URL_TLD_DOT_COM       , EDDYSTONE_URL_COM       ));
        tldMap.add(new TLDMapEntry(URL_TLD_DOT_ORG       , EDDYSTONE_URL_ORG       ));
        tldMap.add(new TLDMapEntry(URL_TLD_DOT_EDU       , EDDYSTONE_URL_EDU       ));
        tldMap.add(new TLDMapEntry(URL_TLD_DOT_NET       , EDDYSTONE_URL_NET       ));
        tldMap.add(new TLDMapEntry(URL_TLD_DOT_INFO      , EDDYSTONE_URL_INFO      ));
        tldMap.add(new TLDMapEntry(URL_TLD_DOT_BIZ       , EDDYSTONE_URL_BIZ       ));
        tldMap.add(new TLDMapEntry(URL_TLD_DOT_GOV       , EDDYSTONE_URL_GOV       ));
    };

    private static byte encodedByteForTopLevelDomain(String tld) {
        byte encodedByte = TLD_NOT_ENCODABLE;
        boolean tldFound = false;
        Iterator<TLDMapEntry> iterator = tldMap.iterator();
        while (! tldFound && iterator.hasNext()) {
            TLDMapEntry entry = iterator.next();
            tldFound = entry.tld.equalsIgnoreCase(tld);
            if (tldFound) {
                encodedByte = entry.encodedByte;
            }
        }
        return encodedByte;
    }

    private static String topLevelDomainForByte(Byte encodedByte) {
        String tld = null;
        boolean tldFound = false;
        Iterator<TLDMapEntry> iterator = tldMap.iterator();
        while (! tldFound && iterator.hasNext()) {
            TLDMapEntry entry = iterator.next();
            tldFound = entry.encodedByte == encodedByte;
            if (tldFound) {
                tld = entry.tld;
            }
        }
        return tld;
    }

    /**
     * Converts the given URL string into a compact byte array using the
     * Eddystone URL encoding scheme.
     *
     * <p><b>Requirements for {@code urlString}:</b></p>
     * <ul>
     *   <li>Must be non-null.</li>
     *   <li>Must begin with {@code http://}, {@code https://},
     *       {@code http://www.}, or {@code https://www.} (case-insensitive).</li>
     *   <li>The remainder of the URL (hostname, optional path) must match the
     *       internal regex that accepts alphanumeric characters, underscores,
     *       hyphens, dots, and forward slashes.</li>
     * </ul>
     *
     * <p><b>Compression rules:</b></p>
     * <ol>
     *   <li>The scheme + optional {@code www.} prefix is replaced by a single
     *       byte ({@code 0x00}–{@code 0x03}).</li>
     *   <li>The hostname is folded to lower-case and written as ASCII bytes.</li>
     *   <li>If the hostname ends with one of the seven recognized TLDs
     *       ({@code .com}, {@code .org}, {@code .edu}, {@code .net},
     *       {@code .info}, {@code .biz}, {@code .gov}), the TLD is replaced
     *       by a single byte ({@code 0x07}–{@code 0x0d}). If a {@code /}
     *       follows the TLD, the combined "TLD+slash" code
     *       ({@code 0x00}–{@code 0x06}) is used instead.</li>
     *   <li>TLDs not in the table above are kept as literal bytes.</li>
     *   <li>The path component (everything after the hostname's first
     *       {@code /}) is written verbatim, preserving original casing.</li>
     * </ol>
     *
     * <p><b>Examples:</b></p>
     * <pre>
     * compress("http://www.example.com")
     *   &rarr; {0x00, 'e','x','a','m','p','l','e', 0x07}
     *
     * compress("http://google.com/123")
     *   &rarr; {0x02, 'g','o','o','g','l','e', 0x00, '1','2','3'}
     *
     * compress("http://google.ca")
     *   &rarr; {0x02, 'g','o','o','g','l','e','.','c','a'}   // .ca is not compressible
     * </pre>
     *
     * @param urlString the URL to compress; must not be {@code null}
     * @return the compressed byte array representing the URL
     * @throws java.net.MalformedURLException if {@code urlString} is
     *         {@code null}, does not start with a supported scheme, or cannot
     *         be parsed as a valid URL
     */
    public static byte[] compress(String urlString) throws MalformedURLException {
        byte[] compressedBytes = null;
        if (urlString != null) {
            // Figure the compressed bytes can't be longer than the original string.
            byte[] byteBuffer = new byte[urlString.length()];
            int byteBufferIndex = 0;
            Arrays.fill(byteBuffer, (byte) 0x00);

            Pattern urlPattern = Pattern.compile(EDDYSTONE_URL_REGEX);
            Matcher urlMatcher = urlPattern.matcher(urlString);
            if (urlMatcher.matches()) {
                // www.
                String wwwdot = urlMatcher.group(EDDYSTONE_URL_WWW_GROUP);
                boolean haswww = (wwwdot != null);

                // Protocol.
                String rawProtocol = urlMatcher.group(EDDYSTONE_URL_PROTOCOL_GROUP);
                String protocol = rawProtocol.toLowerCase();
                if (protocol.equalsIgnoreCase(URL_PROTOCOL_HTTP)) {
                    byteBuffer[byteBufferIndex] = (haswww ? EDDYSTONE_URL_PROTOCOL_HTTP_WWW : EDDYSTONE_URL_PROTOCOL_HTTP);
                }
                else {
                    byteBuffer[byteBufferIndex] = (haswww ? EDDYSTONE_URL_PROTOCOL_HTTPS_WWW : EDDYSTONE_URL_PROTOCOL_HTTPS);
                }
                byteBufferIndex++;

                // Fully-qualified domain name (FQDN).  This includes the hostname and any other components after the dots
                // but BEFORE the first single slash in the URL.
                byte[] hostnameBytes = urlMatcher.group(EDDYSTONE_URL_FQDN_GROUP).getBytes();
                String rawHostname = new String(hostnameBytes);
                String hostname = rawHostname.toLowerCase();
                String[] domains = hostname.split(Pattern.quote("."));

                boolean consumedSlash = false;
                if (domains != null) {
                    // Write the hostname/subdomains prior to the last one.  If there's only one (e. g. http://localhost)
                    // then that's the only thing to write out.
                    byte[] periodBytes = {'.'};
                    int writableDomainsCount = (domains.length == 1 ? 1 : domains.length - 1);
                    for (int domainIndex = 0; domainIndex < writableDomainsCount; domainIndex++) {
                        // Write out leading period, if necessary.
                        if (domainIndex > 0) {
                            System.arraycopy(periodBytes, 0, byteBuffer, byteBufferIndex, periodBytes.length);
                            byteBufferIndex += periodBytes.length;
                        }

                        byte[] domainBytes = domains[domainIndex].getBytes();
                        int domainLength = domainBytes.length;
                        System.arraycopy(domainBytes, 0, byteBuffer, byteBufferIndex, domainLength);
                        byteBufferIndex += domainLength;
                    }

                    // Is the TLD one that we can encode?
                    if (domains.length > 1) {
                        String tld = "." + domains[domains.length - 1];
                        String slash = urlMatcher.group(EDDYSTONE_URL_SLASH_GROUP);
                        String encodableTLDCandidate = (slash == null ? tld : tld + slash);
                        byte encodedTLDByte = encodedByteForTopLevelDomain(encodableTLDCandidate);
                        if (encodedTLDByte != TLD_NOT_ENCODABLE) {
                            byteBuffer[byteBufferIndex++] = encodedTLDByte;
                            consumedSlash = (slash != null);
                        } else {
                            byte[] tldBytes = tld.getBytes();
                            int tldLength = tldBytes.length;
                            System.arraycopy(tldBytes, 0, byteBuffer, byteBufferIndex, tldLength);
                            byteBufferIndex += tldLength;
                        }
                    }
                }

                // Optional slash.
                if (! consumedSlash) {
                    String slash = urlMatcher.group(EDDYSTONE_URL_SLASH_GROUP);
                    if (slash != null) {
                        int slashLength = slash.length();
                        System.arraycopy(slash.getBytes(), 0, byteBuffer, byteBufferIndex, slashLength);
                        byteBufferIndex += slashLength;
                    }
                }

                // Path.
                String path = urlMatcher.group(EDDYSTONE_URL_PATH_GROUP);
                if (path != null) {
                    int pathLength =  path.length();
                    System.arraycopy(path.getBytes(), 0, byteBuffer, byteBufferIndex, pathLength);
                    byteBufferIndex += pathLength;
                }

                // Copy the result.
                compressedBytes = new byte[byteBufferIndex];
                System.arraycopy(byteBuffer, 0, compressedBytes, 0, compressedBytes.length);
            }
            else {
                throw new MalformedURLException();
            }
        }
        else {
            throw new MalformedURLException();
        }
        return compressedBytes;
    }

    /**
     * Restores an Eddystone-compressed byte array back to its original URL
     * string.
     *
     * <p>The first byte determines the scheme and optional {@code www.}
     * prefix. Subsequent bytes are interpreted as either literal ASCII
     * characters or single-byte TLD codes according to the Eddystone URL
     * encoding table (see class-level documentation).</p>
     *
     * <p>Note: this method performs the inverse of {@link #compress(String)},
     * but the round-trip may differ in casing because {@code compress}
     * lower-cases the hostname. For example,
     * {@code compress("HTTP://WWW.Example.COM/Path")} produces bytes that
     * {@code uncompress} will restore as {@code "http://www.example.com/Path"}.</p>
     *
     * @param compressedURL the compressed URL byte array; the first byte must
     *                      be {@code 0x00}–{@code 0x03}
     * @return the reconstructed URL string
     */
    public static String uncompress(byte[] compressedURL) {
        StringBuffer url = new StringBuffer();
        switch (compressedURL[0] & 0x0f) {
            case EDDYSTONE_URL_PROTOCOL_HTTP_WWW:
                url.append(URL_PROTOCOL_HTTP_WWW_DOT);
                break;
            case EDDYSTONE_URL_PROTOCOL_HTTPS_WWW:
                url.append(URL_PROTOCOL_HTTPS_WWW_DOT);
                break;
            case EDDYSTONE_URL_PROTOCOL_HTTP:
                url.append(URL_PROTOCOL_HTTP_COLON_SLASH_SLASH);
                break;
            case EDDYSTONE_URL_PROTOCOL_HTTPS:
                url.append(URL_PROTOCOL_HTTPS_COLON_SLASH_SLASH);
                break;
            default:
                break;
        }
        byte lastByte = -1;
        for (int i = 1; i < compressedURL.length; i++) {
            byte b = compressedURL[i];
            if (lastByte == 0 && b == 0 ) {
                break;
            }
            lastByte = b;
            String tld = topLevelDomainForByte(b);
            if (tld != null) {
                url.append(tld);
            }
            else {
                url.append((char) b);
            }
        }

        return url.toString();
    }
}