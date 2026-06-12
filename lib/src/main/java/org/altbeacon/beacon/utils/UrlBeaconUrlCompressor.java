package org.altbeacon.beacon.utils;

import java.net.MalformedURLException;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.Iterator;
import java.util.List;
import java.util.regex.Matcher;
import java.util.regex.Pattern;

/**
 * Compresses and decompresses URLs for Eddystone-URL (Uri Beacon) BLE advertisements.
 *
 * <p>The Eddystone-URL frame encodes a URL into a compact byte array suitable for
 * broadcasting inside a Bluetooth Low Energy advertisement packet, where every byte
 * counts.  This class implements the compression scheme defined by the
 * <a href="https://github.com/google/uribeacon">Uri Beacon / Eddystone-URL</a>
 * specification.</p>
 *
 * <h3>Supported URL schemes</h3>
 *
 * <p>The URL <strong>must</strong> begin with one of the following schemes
 * (matched case-insensitively, e.g. {@code HTTP://} is accepted):</p>
 *
 * <table>
 *   <caption>URL scheme encoding</caption>
 *   <tr><th>Scheme</th><th>Protocol byte</th></tr>
 *   <tr><td>{@code http://www.}</td><td>{@code 0x00}</td></tr>
 *   <tr><td>{@code https://www.}</td><td>{@code 0x01}</td></tr>
 *   <tr><td>{@code http://}</td><td>{@code 0x02}</td></tr>
 *   <tr><td>{@code https://}</td><td>{@code 0x03}</td></tr>
 * </table>
 *
 * <p>Any other scheme (e.g. {@code ftp://}) causes
 * {@link #compress(String) compress} to throw
 * {@link java.net.MalformedURLException MalformedURLException}.</p>
 *
 * <h3>Encodable top-level domains (TLDs)</h3>
 *
 * <p>Only the following seven TLDs are mapped to a single byte.  When the TLD is
 * immediately followed by a {@code /} (i.e. a non-empty path follows), the
 * <em>slash variant</em> is used, absorbing the slash into the same byte.</p>
 *
 * <table>
 *   <caption>TLD encoding table</caption>
 *   <tr><th>TLD (no path)</th><th>Byte</th><th>TLD + {@code /} (path follows)</th><th>Byte</th></tr>
 *   <tr><td>{@code .com}</td><td>{@code 0x07}</td><td>{@code .com/}</td><td>{@code 0x00}</td></tr>
 *   <tr><td>{@code .org}</td><td>{@code 0x08}</td><td>{@code .org/}</td><td>{@code 0x01}</td></tr>
 *   <tr><td>{@code .edu}</td><td>{@code 0x09}</td><td>{@code .edu/}</td><td>{@code 0x02}</td></tr>
 *   <tr><td>{@code .net}</td><td>{@code 0x0a}</td><td>{@code .net/}</td><td>{@code 0x03}</td></tr>
 *   <tr><td>{@code .info}</td><td>{@code 0x0b}</td><td>{@code .info/}</td><td>{@code 0x04}</td></tr>
 *   <tr><td>{@code .biz}</td><td>{@code 0x0c}</td><td>{@code .biz/}</td><td>{@code 0x05}</td></tr>
 *   <tr><td>{@code .gov}</td><td>{@code 0x0d}</td><td>{@code .gov/}</td><td>{@code 0x06}</td></tr>
 * </table>
 *
 * <p>Any TLD not listed above (e.g. {@code .ca}, {@code .co}, {@code .io}) is
 * <strong>not</strong> compressed and is instead written as literal ASCII bytes.</p>
 *
 * <h3>Case handling</h3>
 *
 * <ul>
 *   <li>The URL scheme ({@code http}/{@code https}) and the optional
 *       {@code www.} prefix are matched case-insensitively.</li>
 *   <li>The hostname (including subdomains and the TLD) is
 *       <strong>normalized to lower case</strong> before encoding.  For example,
 *       {@code HTTP://WWW.Example.COM} is compressed identically to
 *       {@code http://www.example.com}.</li>
 *   <li>The path component <strong>preserves its original case</strong>.
 *       For example, in {@code http://goo.gl/C2HC48} the path {@code C2HC48}
 *       keeps its mixed case.</li>
 * </ul>
 *
 * <h3>Path handling</h3>
 *
 * <p>The path component (everything after the hostname and optional trailing slash)
 * is always written as literal bytes without any compression.  If the URL contains
 * a {@code /} between the hostname and the path and the TLD is encodable, the slash
 * is absorbed into the TLD byte (the slash variant).  Otherwise the slash is written
 * as a literal {@code /} byte.</p>
 *
 * <h3>When {@code MalformedURLException} is thrown</h3>
 *
 * <p>{@link #compress(String) compress} throws
 * {@link java.net.MalformedURLException MalformedURLException} when:</p>
 * <ul>
 *   <li>The input string is {@code null}.</li>
 *   <li>The URL does not match the expected pattern, i.e. it does not start with
 *       {@code http://} or {@code https://} (case-insensitive).</li>
 * </ul>
 *
 * <h3>Usage example</h3>
 *
 * <pre>{@code
 * import org.altbeacon.beacon.utils.UrlBeaconUrlCompressor;
 * import java.net.MalformedURLException;
 *
 * try {
 *     // Compress a URL into the Eddystone-URL byte representation.
 *     byte[] compressed = UrlBeaconUrlCompressor.compress("https://www.example.com/hello");
 *     // compressed == { 0x01, 'e','x','a','m','p','l','e', 0x00, 'h','e','l','l','o' }
 *
 *     // Decompress back to a URL string.
 *     String url = UrlBeaconUrlCompressor.uncompress(compressed);
 *     // url == "https://www.example.com/hello"
 * } catch (MalformedURLException e) {
 *     // The URL was null or did not start with http:// or https://
 * }
 * }</pre>
 *
 * @see <a href="https://github.com/google/uribeacon">Eddystone-URL / Uri Beacon specification</a>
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
     * Compresses a URL string into the Eddystone-URL byte representation.
     *
     * <p>The URL must start with {@code http://} or {@code https://}
     * (case-insensitive), optionally followed by {@code www.}.  The scheme and
     * hostname are normalized to lower case; the path preserves its original
     * case.  Recognized TLDs ({@code .com}, {@code .org}, {@code .edu},
     * {@code .net}, {@code .info}, {@code .biz}, {@code .gov}) are encoded as a
     * single byte; all other TLDs are written as literal ASCII.  See the
     * {@linkplain UrlBeaconUrlCompressor class documentation} for the full
     * encoding tables.</p>
     *
     * <h4>Examples</h4>
     * <table>
     *   <caption>Compression examples</caption>
     *   <tr><th>Input URL</th><th>Compressed bytes (hex)</th></tr>
     *   <tr><td>{@code http://www.google.com}</td>
     *       <td>{@code 00 67 6f 6f 67 6c 65 07}</td></tr>
     *   <tr><td>{@code https://goo.gl/C2HC48}</td>
     *       <td>{@code 03 67 6f 6f 2e 67 6c 2f 43 32 48 43 34 38}</td></tr>
     *   <tr><td>{@code http://example.ca/path}</td>
     *       <td>{@code 02 65 78 61 6d 70 6c 65 2e 63 61 2f 70 61 74 68}</td></tr>
     * </table>
     *
     * @param urlString the URL to compress; must not be {@code null}
     * @return a byte array containing the compressed URL
     * @throws MalformedURLException if {@code urlString} is {@code null} or
     *         does not match the pattern
     *         {@code ^(http|https)://(www.)?...} (case-insensitive)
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
     * Decompresses an Eddystone-URL byte array back into a URL string.
     *
     * <p>The first byte selects the URL scheme (see the
     * {@linkplain UrlBeaconUrlCompressor class documentation} for the protocol
     * byte table).  Subsequent bytes are interpreted as literal ASCII characters,
     * except for bytes {@code 0x00}–{@code 0x0d} which are expanded to their
     * corresponding TLD strings (e.g. {@code 0x07} &rarr; {@code .com},
     * {@code 0x00} &rarr; {@code .com/}).  Decompression stops at the first pair
     * of consecutive zero bytes or at the end of the array.</p>
     *
     * @param compressedURL the compressed URL byte array, as produced by
     *        {@link #compress(String)}
     * @return the decompressed URL string
     */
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