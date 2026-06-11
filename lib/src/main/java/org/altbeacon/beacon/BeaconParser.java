package org.altbeacon.beacon;

import android.annotation.TargetApi;
import android.bluetooth.BluetoothDevice;
import android.os.Build;
import android.util.Log;

import org.altbeacon.beacon.logging.LogManager;
import org.altbeacon.bluetooth.BleAdvertisement;
import org.altbeacon.bluetooth.Pdu;

import java.io.Serializable;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.List;
import java.util.regex.Matcher;
import java.util.regex.Pattern;

/**
 * Created by dyoung on 7/21/14.
 *
 * <p>A {@code BeaconParser} tells the library how to decode (and encode) a beacon's fields
 * from a Bluetooth LE advertisement.  You describe the wire format with a short
 * <em>layout string</em> that maps byte offsets to identifiers, data fields, a power
 * calibration value, and an optional matching byte sequence that distinguishes this beacon
 * type from others.</p>
 *
 * <h3>Quick start</h3>
 *
 * <p>Register a parser with {@link BeaconManager} before starting to range or monitor:</p>
 *
 * <pre><code>
 * // Manufacturer-data beacon (e.g. AltBeacon)
 * BeaconManager.getBeaconParsers().add(new BeaconParser("my-custom-beacon")
 *     .setBeaconLayout("m:2-3=beac,i:4-19,i:20-21,i:22-23,p:24-24,d:25-25"));
 *
 * // GATT service-data beacon (e.g. Eddystone-UID)
 * BeaconManager.getBeaconParsers().add(new BeaconParser("eddystone-uid")
 *     .setBeaconLayout("s:0-1=feaa,m:2-2=00,p:3-3:-41,i:4-13,i:14-19"));
 * </code></pre>
 *
 * <h3>Two advertisement styles</h3>
 *
 * <p>BLE beacons use one of two PDU types, and offsets in the layout string are relative to
 * different starting points depending on which type is used:</p>
 *
 * <ul>
 *   <li><b>Manufacturer Specific Data (AD type 0xFF)</b> &ndash; offsets are relative to
 *       the first byte of the two-byte <em>company code</em>.  Bytes 0-1 are therefore the
 *       company code (transmitted in little-endian order per the Bluetooth Core Spec) and are
 *       automatically stored in {@link Beacon#getManufacturer()}.  Your matching expression
 *       ({@code m}) should normally start at offset 2 or later so that the parser is not
 *       restricted to a single manufacturer.</li>
 *   <li><b>GATT Service Data (AD types 0x16 / 0x20 / 0x21)</b> &ndash; offsets are relative
 *       to the first byte of the service UUID inside the PDU.  Use the {@code s} prefix to
 *       match the service UUID (e.g. {@code s:0-1=feaa} for Eddystone's 16-bit UUID).  The
 *       service UUID is always transmitted little-endian on the wire; in the layout you write
 *       it in <em>big-endian</em> (natural reading order).</li>
 * </ul>
 *
 * <h3>Predefined layouts</h3>
 *
 * <p>The following constants are provided for common beacon types:</p>
 * <ul>
 *   <li>{@link #ALTBEACON_LAYOUT} &ndash; AltBeacon</li>
 *   <li>{@link #EDDYSTONE_UID_LAYOUT} &ndash; Eddystone-UID</li>
 *   <li>{@link #EDDYSTONE_URL_LAYOUT} &ndash; Eddystone-URL (variable-length identifier)</li>
 *   <li>{@link #EDDYSTONE_TLM_LAYOUT} &ndash; Eddystone-TLM (extra frame, data-only)</li>
 *   <li>{@link #URI_BEACON_LAYOUT} &ndash; UriBeacon</li>
 * </ul>
 *
 * <h3>Custom parser example &ndash; hypothetical manufacturer beacon</h3>
 *
 * <p>Suppose a proprietary beacon puts a 2-byte type code {@code 0xABCD} at offsets 2-3,
 * followed by an 8-byte identifier, a 2-byte counter (little-endian), and a 1-byte TX power
 * at offset 13.  The layout and registration would be:</p>
 *
 * <pre><code>
 * //                      type code    identifier   counter(LE)   TX power
 * //                      |            |            |             |
 * String layout = "m:2-3=abcd,i:4-11,d:12-13l,p:14-14";
 *
 * BeaconManager.getBeaconParsers().add(
 *     new BeaconParser("my-mfr-beacon")
 *         .setBeaconLayout(layout));
 * </code></pre>
 *
 * <p>For full layout syntax details, see {@link #setBeaconLayout(String)}.</p>
 *
 * @see #setBeaconLayout(String)
 * @see #addExtraDataParser(BeaconParser)
 * @see AltBeaconParser
 */
public class BeaconParser implements Serializable {
    private static final String TAG = "BeaconParser";
    public static final String ALTBEACON_LAYOUT = "m:2-3=beac,i:4-19,i:20-21,i:22-23,p:24-24,d:25-25";
    public static final String EDDYSTONE_TLM_LAYOUT = "x,s:0-1=feaa,m:2-2=20,d:3-3,d:4-5,d:6-7,d:8-11,d:12-15";
    public static final String EDDYSTONE_UID_LAYOUT = "s:0-1=feaa,m:2-2=00,p:3-3:-41,i:4-13,i:14-19";
    public static final String EDDYSTONE_URL_LAYOUT = "s:0-1=feaa,m:2-2=10,p:3-3:-41,i:4-21v";
    public static final String URI_BEACON_LAYOUT = "s:0-1=fed8,m:2-2=00,p:3-3:-41,i:4-21v";
    private static final Pattern I_PATTERN = Pattern.compile("i\\:(\\d+)\\-(\\d+)([blv]*)?");
    private static final Pattern M_PATTERN = Pattern.compile("m\\:(\\d+)-(\\d+)\\=([0-9A-Fa-f]+)");
    private static final Pattern S_PATTERN = Pattern.compile("s\\:(\\d+)-(\\d+)\\=([0-9A-Fa-f\\-]+)");
    private static final Pattern D_PATTERN = Pattern.compile("d\\:(\\d+)\\-(\\d+)([bl]*)?");
    private static final Pattern P_PATTERN = Pattern.compile("p\\:(\\d+)?\\-(\\d+)?\\:?([\\-\\d]+)?");
    private static final Pattern X_PATTERN = Pattern.compile("x");
    private static final char[] HEX_ARRAY = {'0','1','2','3','4','5','6','7','8','9','a','b','c','d','e','f'};
    private static final String LITTLE_ENDIAN_SUFFIX = "l";
    private static final String VARIABLE_LENGTH_SUFFIX = "v";

    protected String mBeaconLayout;
    private Long mMatchingBeaconTypeCode;
    protected final List<Integer> mIdentifierStartOffsets = new ArrayList<Integer>();
    protected final List<Integer> mIdentifierEndOffsets = new ArrayList<Integer>();
    protected final List<Boolean> mIdentifierLittleEndianFlags = new ArrayList<Boolean>();
    protected final List<Integer> mDataStartOffsets = new ArrayList<Integer>();
    protected final List<Integer> mDataEndOffsets = new ArrayList<Integer>();
    protected final List<Boolean> mDataLittleEndianFlags = new ArrayList<Boolean>();
    protected final List<Boolean> mIdentifierVariableLengthFlags = new ArrayList<Boolean>();
    protected Integer mMatchingBeaconTypeCodeStartOffset;
    protected Integer mMatchingBeaconTypeCodeEndOffset;
    protected Integer mServiceUuidStartOffset;
    protected Integer mServiceUuidEndOffset;
    protected Long mServiceUuid;
    protected byte[] mServiceUuid128Bit = {};
    protected Boolean mExtraFrame;

    protected Integer mPowerStartOffset;
    protected Integer mPowerEndOffset;
    protected Integer mDBmCorrection;
    protected Integer mLayoutSize;
    protected Boolean mAllowPduOverflow = true;
    protected String mIdentifier;
    protected int[] mHardwareAssistManufacturers = new int[] { 0x004c };

    protected List<BeaconParser> extraParsers = new ArrayList<BeaconParser>();


    /**
     * Makes a new BeaconParser.  Should normally be immediately followed by a call to #setLayout
     */
    public BeaconParser() {
    }

    /**
     * Makes a new BeaconParser with an identifier that can be used to identify beacons decoded with
     * this parser
     */
    public BeaconParser(String identifier) {
        mIdentifier = identifier;
    }

    /**
     * <p>Defines a beacon field parsing algorithm based on a string designating the zero-indexed
     * offsets to bytes within a BLE advertisement.</p>
     *
     * <h3>Layout string grammar</h3>
     *
     * <p>A layout string is a comma-separated list of <em>terms</em>.  Each term starts with a
     * single-letter prefix that declares its role:</p>
     *
     * <table border="1" cellpadding="4">
     *   <tr><th>Prefix</th><th>Syntax</th><th>Required?</th><th>Description</th></tr>
     *   <tr>
     *     <td>{@code m}</td>
     *     <td>{@code m:START-END=HEX}</td>
     *     <td>Exactly one (unless {@code x} is present)</td>
     *     <td>Matching beacon type code.  The parser only fires when the bytes at offsets
     *         {@code START} through {@code END} (inclusive) equal the big-endian hex value
     *         {@code HEX}.  Example: {@code m:2-3=beac}</td>
     *   </tr>
     *   <tr>
     *     <td>{@code s}</td>
     *     <td>{@code s:START-END=HEX}</td>
     *     <td>Optional (only for GATT service-data beacons)</td>
     *     <td>Service UUID to match.  Write the UUID in big-endian (natural reading order) in the
     *         layout; the library automatically converts to little-endian for on-air matching
     *         as required by the Bluetooth Core Spec.  Supported lengths:
     *         <b>2 bytes</b> (16-bit UUID, e.g. {@code s:0-1=feaa}),
     *         <b>4 bytes</b> (32-bit UUID, e.g. {@code s:0-3=0000feaa}), and
     *         <b>16 bytes</b> (128-bit UUID, e.g. {@code s:0-15=01020304-0506-0708-090a-0b0c0d0e0f10}).
     *         Dashes in 128-bit UUIDs are allowed and stripped before parsing.</td>
     *   </tr>
     *   <tr>
     *     <td>{@code i}</td>
     *     <td>{@code i:START-END[l][v]}</td>
     *     <td>At least one (unless {@code x} is present)</td>
     *     <td>Identifier field.  Multiple {@code i} terms are allowed; they populate
     *         {@link Beacon#getIdentifiers()} in declaration order.  Optional suffixes:
     *         {@code l} = little-endian, {@code v} = variable length (see below).</td>
     *   </tr>
     *   <tr>
     *     <td>{@code p}</td>
     *     <td>{@code p:START-END[:CORRECTION]}</td>
     *     <td>Exactly one (unless {@code x} is present)</td>
     *     <td>Signed TX power calibration byte(s).  The optional {@code :CORRECTION} is an
     *         integer (positive or negative) added to the parsed value.  Use this when the
     *         beacon's power byte represents a reference distance other than 1&nbsp;m; for
     *         example Eddystone calibrates at 0&nbsp;m, so a correction of {@code -41} converts
     *         it to an approximate 1&nbsp;m value: {@code p:3-3:-41}.</td>
     *   </tr>
     *   <tr>
     *     <td>{@code d}</td>
     *     <td>{@code d:START-END[l]}</td>
     *     <td>Optional, multiple allowed</td>
     *     <td>Data field.  Parsed as an unsigned integer and stored in
     *         {@link Beacon#getDataFields()} in declaration order.  Optional suffix:
     *         {@code l} = little-endian.</td>
     *   </tr>
     *   <tr>
     *     <td>{@code x}</td>
     *     <td>{@code x} (standalone, no colon)</td>
     *     <td>Optional</td>
     *     <td>Marks this layout as an <em>extra frame</em>: a secondary advertisement from a
     *         multi-frame beacon (e.g.&nbsp;Eddystone-TLM).  Extra-frame layouts do not
     *         require {@code i} or {@code p} terms and produce {@link Beacon} objects that
     *         carry only data fields.  Register them with
     *         {@link #addExtraDataParser(BeaconParser)} on the primary parser.</td>
     *   </tr>
     * </table>
     *
     * <h3>Byte offsets &amp; manufacturer code (offsets 0-1)</h3>
     *
     * <p><b>Manufacturer-data beacons (AD type 0xFF):</b> all offsets are relative to the first
     * byte of the two-byte company code inside the Manufacturer Specific Data PDU.  Bytes 0-1
     * are therefore the company code, transmitted <em>little-endian</em> per the Bluetooth Core
     * Spec.  The library reads bytes 0-1 automatically and stores the result in
     * {@link Beacon#getManufacturer()}.</p>
     *
     * <p><b>Do not match on bytes 0-1</b> unless you intentionally want to restrict to a single
     * manufacturer.  Start your {@code m} expression at offset 2 or later:</p>
     *
     * <pre>
     *   Good:  "m:2-3=beac, ..."   &larr; matches any manufacturer that uses type code 0xBEAC
     *   Bad:   "m:0-3=4c00beac,..."  &larr; only matches manufacturer 0x004C (Apple)
     * </pre>
     *
     * <p><b>GATT service-data beacons (AD types 0x16 / 0x20 / 0x21):</b> offsets are relative
     * to the first byte of the service UUID inside the Service Data PDU.  Use the {@code s}
     * prefix to declare and match the service UUID (e.g. {@code s:0-1=feaa}); remaining fields
     * follow sequentially after the UUID bytes.</p>
     *
     * <h3>Endianness (the {@code l} suffix)</h3>
     *
     * <p>By default every {@code i} and {@code d} field is parsed as <b>big-endian</b> (most
     * significant byte first).  Append the letter {@code l} (lowercase L) to parse the field
     * as <b>little-endian</b> (least significant byte first):</p>
     *
     * <pre>
     *   "i:4-5"   &rarr; big-endian:    bytes [0x01, 0x02] &rarr; 0x0102
     *   "i:4-5l"  &rarr; little-endian: bytes [0x01, 0x02] &rarr; 0x0201
     * </pre>
     *
     * <p>The {@code l} suffix applies only to {@code i} and {@code d} terms.  The {@code s}
     * (service UUID) field is <em>always</em> matched in little-endian order because the
     * Bluetooth Core Spec mandates that service UUIDs are transmitted little-endian.  You still
     * write the UUID value in big-endian (natural reading order) in the layout string; the
     * library handles the byte-swap internally.</p>
     *
     * <p>The {@code m} (matching type code) value is always compared big-endian as written in
     * the layout.  The {@code p} (power) field is always read big-endian.</p>
     *
     * <h3>Variable-length identifiers (the {@code v} suffix)</h3>
     *
     * <p>Append the letter {@code v} to an {@code i} term to declare a variable-length
     * identifier (may be combined with {@code l}, e.g. {@code i:4-21lv}):</p>
     *
     * <pre>
     *   "s:0-1=feaa,m:2-2=10,p:3-3:-41,i:4-21v"
     * </pre>
     *
     * <p>Here, identifier 0 is declared to span offsets 4 through 21 (up to 18 bytes), but if
     * the actual PDU is shorter, the identifier is silently truncated to whatever bytes are
     * available.  If the PDU is so short that even the start offset is beyond the PDU end, the
     * packet is rejected as malformed and {@code fromScanData} returns {@code null}.</p>
     *
     * <p>Without the {@code v} suffix, a PDU that is too short for a declared identifier is
     * either zero-padded (when {@link #setAllowPduOverflow(Boolean)} is {@code true}, the
     * default) or causes the packet to be rejected entirely (when set to {@code false}).</p>
     *
     * <h3>Extra frames / multi-frame beacons</h3>
     *
     * <p>Some beacon protocols transmit more than one advertisement type.  For example,
     * Eddystone beacons can transmit UID frames and TLM (telemetry) frames on the same service
     * UUID.  To decode both:</p>
     *
     * <ol>
     *   <li>Register the primary parser (the one with identifiers) normally.</li>
     *   <li>Create a second parser whose layout starts with {@code x,} and register it via
     *       {@link #addExtraDataParser(BeaconParser)} on the primary parser.</li>
     * </ol>
     *
     * <pre><code>
     * BeaconParser uidParser = new BeaconParser("eddystone-uid")
     *     .setBeaconLayout("s:0-1=feaa,m:2-2=00,p:3-3:-41,i:4-13,i:14-19");
     *
     * BeaconParser tlmParser = new BeaconParser("eddystone-tlm")
     *     .setBeaconLayout("x,s:0-1=feaa,m:2-2=20,d:3-3,d:4-5,d:6-7,d:8-11,d:12-15");
     *
     * uidParser.addExtraDataParser(tlmParser);
     * BeaconManager.getBeaconParsers().add(uidParser);
     * </code></pre>
     *
     * <p>The extra parser's data fields are merged into the {@link Beacon} that was identified
     * by the primary parser.  Only the primary parser needs to be added to
     * {@link BeaconManager}.</p>
     *
     * <h3>Complete examples</h3>
     *
     * <h4>1. Custom manufacturer-data beacon</h4>
     *
     * <p>A hypothetical beacon uses manufacturer-specific data (AD type 0xFF) with a 2-byte
     * type code {@code 0xCAFE} at offsets 2-3, a 16-byte UUID identifier, a 2-byte major
     * (big-endian), a 2-byte minor (big-endian), and 1-byte TX power:</p>
     *
     * <pre><code>
     * // Byte map (offsets within manufacturer data PDU):
     * //   0-1   Company code (auto-parsed, do NOT include in 'm')
     * //   2-3   Type code 0xCAFE
     * //   4-19  UUID (16 bytes, big-endian)
     * //  20-21  Major (2 bytes, big-endian)
     * //  22-23  Minor (2 bytes, big-endian)
     * //  24     TX power (signed byte)
     *
     * BeaconManager.getBeaconParsers().add(
     *     new BeaconParser("custom-mfr")
     *         .setBeaconLayout("m:2-3=cafe,i:4-19,i:20-21,i:22-23,p:24-24"));
     * </code></pre>
     *
     * <h4>2. Custom GATT service-data beacon with little-endian data</h4>
     *
     * <p>A beacon advertises on 16-bit GATT service UUID {@code 0xFE9A} with a 1-byte frame
     * type {@code 0x01} at offset 2, a 6-byte identifier, a 4-byte little-endian counter, and
     * TX power at offset 12 with a -20&nbsp;dBm correction:</p>
     *
     * <pre><code>
     * // Byte map (offsets within service data PDU):
     * //   0-1   Service UUID 0xFE9A (write big-endian; matched little-endian on air)
     * //   2     Frame type 0x01
     * //   3-8   Identifier (6 bytes)
     * //   9-12  Counter (4 bytes, little-endian)
     * //  13     TX power (correction: -20)
     *
     * BeaconManager.getBeaconParsers().add(
     *     new BeaconParser("custom-gatt")
     *         .setBeaconLayout("s:0-1=fe9a,m:2-2=01,i:3-8,d:9-12l,p:13-13:-20"));
     * </code></pre>
     *
     * <h4>3. Variable-length identifier (URL-style beacon)</h4>
     *
     * <pre><code>
     * // The identifier occupies up to 18 bytes but may be shorter if the URL is short.
     * BeaconManager.getBeaconParsers().add(
     *     new BeaconParser("url-style")
     *         .setBeaconLayout("s:0-1=feaa,m:2-2=10,p:3-3:-41,i:4-21v"));
     * </code></pre>
     *
     * <p>If the expression cannot be parsed, a {@link BeaconLayoutException} is thrown.</p>
     *
     * @param beaconLayout the layout string (e.g. {@code "m:2-3=beac,i:4-19,i:20-21,i:22-23,p:24-24,d:25-25"})
     * @return this {@code BeaconParser} instance for method chaining
     * @throws BeaconLayoutException if the layout string cannot be parsed
     * @see #addExtraDataParser(BeaconParser)
     * @see #setAllowPduOverflow(Boolean)
     */
    public BeaconParser setBeaconLayout(String beaconLayout) {
        LogManager.d(TAG, "API setBeaconLayout "+beaconLayout);

        mBeaconLayout = beaconLayout;
        Log.d(TAG, "Parsing beacon layout: "+beaconLayout);

        String[] terms =  beaconLayout.split(",");
        mExtraFrame = false; // this is not an extra frame by default

        for (String term : terms) {
            boolean found = false;

            Matcher matcher = I_PATTERN.matcher(term);
            while (matcher.find()) {
                found = true;
                try {
                    int startOffset = Integer.parseInt(matcher.group(1));
                    int endOffset = Integer.parseInt(matcher.group(2));
                    Boolean littleEndian = matcher.group(3).contains(LITTLE_ENDIAN_SUFFIX);
                    mIdentifierLittleEndianFlags.add(littleEndian);
                    Boolean variableLength = matcher.group(3).contains(VARIABLE_LENGTH_SUFFIX);
                    mIdentifierVariableLengthFlags.add(variableLength);
                    mIdentifierStartOffsets.add(startOffset);
                    mIdentifierEndOffsets.add(endOffset);
                } catch (NumberFormatException e) {
                    throw new BeaconLayoutException("Cannot parse integer byte offset in term: " + term);
                }
            }
            matcher = D_PATTERN.matcher(term);
            while (matcher.find()) {
                found = true;
                try {
                    int startOffset = Integer.parseInt(matcher.group(1));
                    int endOffset = Integer.parseInt(matcher.group(2));
                    Boolean littleEndian = matcher.group(3).contains("l");
                    mDataLittleEndianFlags.add(littleEndian);
                    mDataStartOffsets.add(startOffset);
                    mDataEndOffsets.add(endOffset);
                } catch (NumberFormatException e) {
                    throw new BeaconLayoutException("Cannot parse integer byte offset in term: " + term);
                }
            }
            matcher = P_PATTERN.matcher(term);

            while (matcher.find()) {
                found = true;
                String correctionString = "none";
                try {
                    if (matcher.group(1) != null && matcher.group(2) != null) {
                        int startOffset = Integer.parseInt(matcher.group(1));
                        int endOffset = Integer.parseInt(matcher.group(2));
                        mPowerStartOffset=startOffset;
                        mPowerEndOffset=endOffset;
                    }

                    int dBmCorrection = 0;
                    if (matcher.group(3) != null) {
                        correctionString = matcher.group(3);
                        dBmCorrection = Integer.parseInt(correctionString);
                    }
                    mDBmCorrection=dBmCorrection;
                } catch (NumberFormatException e) {
                    throw new BeaconLayoutException("Cannot parse integer power byte offset ("+correctionString+") in term: " + term);
                }
            }
            matcher = M_PATTERN.matcher(term);
            while (matcher.find()) {
                found = true;
                try {
                    int startOffset = Integer.parseInt(matcher.group(1));
                    int endOffset = Integer.parseInt(matcher.group(2));
                    mMatchingBeaconTypeCodeStartOffset = startOffset;
                    mMatchingBeaconTypeCodeEndOffset = endOffset;
                } catch (NumberFormatException e) {
                    throw new BeaconLayoutException("Cannot parse integer byte offset in term: " + term);
                }
                String hexString = matcher.group(3);
                try {
                    mMatchingBeaconTypeCode = Long.decode("0x"+hexString);
                }
                catch (NumberFormatException e) {
                    throw new BeaconLayoutException("Cannot parse beacon type code: "+hexString+" in term: " + term);
                }
            }
            matcher = S_PATTERN.matcher(term);
            while (matcher.find()) {
                found = true;
                try {
                    int startOffset = Integer.parseInt(matcher.group(1));
                    int endOffset = Integer.parseInt(matcher.group(2));
                    mServiceUuidStartOffset = startOffset;
                    mServiceUuidEndOffset = endOffset;
                } catch (NumberFormatException e) {
                    throw new BeaconLayoutException("Cannot parse integer byte offset in term: " + term);
                }
                String hexString = matcher.group(3);
                int serviceUuidByteLength = mServiceUuidEndOffset - mServiceUuidStartOffset + 1;
                if (serviceUuidByteLength == 2) {
                    try {
                        mServiceUuid = Long.decode("0x" + hexString);
                    } catch (NumberFormatException e) {
                        throw new BeaconLayoutException("Cannot parse serviceUuid: " + hexString + " in term: " + term);
                    }
                } else if (serviceUuidByteLength == 16 || serviceUuidByteLength == 4) {
                    String bytesString = hexString.replace("-", "");
                    if ((bytesString.length()/2) != serviceUuidByteLength) {
                        throw new BeaconLayoutException("ServiceUuid specified: "+hexString+" must be "+serviceUuidByteLength+" bytes long but is "+(bytesString.length()/2)+" bytes long in term: " + term);
                    }
                    mServiceUuid128Bit = new byte[serviceUuidByteLength];
                    for (int i = 0; i < serviceUuidByteLength; i++) {
                        String byteString = bytesString.substring(i*2,i*2+2);
                        try {
                            mServiceUuid128Bit[serviceUuidByteLength-i-1] = (byte) Integer.parseInt(byteString, 16);
                        }
                        catch (NumberFormatException e) {
                            throw new BeaconLayoutException("Cannot parse serviceUuid byte "+byteString+" in term: " + term);
                        }
                    }
                }
                else {
                    throw new BeaconLayoutException("Cannot parse serviceUuid -- it must be 2, 4 or 16 bytes long: " + hexString + " in term: " + term);
                }
            }
            matcher = X_PATTERN.matcher(term);
            while (matcher.find()) {
                found = true;
                mExtraFrame = true;
            }

            if (!found) {
                LogManager.d(TAG, "cannot parse term %s", term);
                throw new BeaconLayoutException("Cannot parse beacon layout term: " + term);
            }
        }
        mLayoutSize = calculateLayoutSize();
        return this;
    }

    /**
     * Adds a <code>BeaconParser</code> used for parsing extra BLE beacon advertisement packets for
     * beacons that send multiple different advertisement packets (for example, Eddystone-TLM)
     *
     * @param extraDataParser a parser that must be configured with an "extra layout" prefix
     * @return true when the extra parser is added successfully
     */
    public boolean addExtraDataParser(BeaconParser extraDataParser) {
        //add an extra data parser only if it is not null and it is an extra frame parser
        return extraDataParser != null && extraDataParser.mExtraFrame && extraParsers.add(extraDataParser);
    }

    /**
     * Gets a list of extra parsers configured for this <code>BeaconParser</code>.
     *
     * @see #addExtraDataParser
     * @see #setBeaconLayout
     * @return
     */
    public List<BeaconParser> getExtraDataParsers() {
        return new ArrayList<>(extraParsers);
    }

    /**
     * Gets an optional identifier field that may be used to identify this parser.  If set, it will
     * be passed along to any beacons decoded with this parser.
     * @return
     */
    public String getIdentifier() {
        return mIdentifier;
    }

    /**
     * Returns a list of Bluetooth manufacturer codes which will be used for hardware-assisted
     * accelerated looking for this beacon type
     *
     * The possible codes are defined on this list:
     * https://www.bluetooth.org/en-us/specification/assigned-numbers/company-identifiers
     *
     * @return manufacturers
     */
    public int[] getHardwareAssistManufacturers() {
        return mHardwareAssistManufacturers;
    }

    /**
     * Sets a list of Bluetooth manufacturer codes which will be used for hardware-assisted
     * accelerated looking for this beacon type
     *
     * The possible codes are defined on this list:
     * https://www.bluetooth.org/en-us/specification/assigned-numbers/company-identifiers
     *
     */
    public void setHardwareAssistManufacturerCodes(int[] manufacturers) {
        mHardwareAssistManufacturers = manufacturers;
    }

    /**
     * Setting to true indicates that packets should be rejected if the PDU length is too short for
     * the fields.  Some beacons transmit malformed PDU packets that understate their length, so
     * this defaults to false.
     * @param enabled
     */
    public void setAllowPduOverflow(Boolean enabled) {
        mAllowPduOverflow = enabled;
    }

    /**
     * @see #mMatchingBeaconTypeCode
     * @return
     */
    public Long getMatchingBeaconTypeCode() {
        if (mMatchingBeaconTypeCode == null) {
            return -1l;
        }
        return mMatchingBeaconTypeCode;
    }

    /**
     * see #mMatchingBeaconTypeCodeStartOffset
     * @return
     */
    public int getMatchingBeaconTypeCodeStartOffset() {
        if (mMatchingBeaconTypeCodeStartOffset == null) {
            return -1;
        }
        return mMatchingBeaconTypeCodeStartOffset;
    }

    /**
     * see #mMatchingBeaconTypeCodeEndOffset
     * @return
     */
    public int getMatchingBeaconTypeCodeEndOffset() {
        if (mMatchingBeaconTypeCodeEndOffset == null) {
            return -1;
        }
        return mMatchingBeaconTypeCodeEndOffset;
    }


    /**
     * @see #mServiceUuid
     * @return
     */
    public Long getServiceUuid() {
        return mServiceUuid;
    }

    /**
     * @see #mServiceUuid128Bit
     * @return
     */
    public byte[] getServiceUuid128Bit() {
        return mServiceUuid128Bit;
    }


    /**
     * see #mServiceUuidStartOffset
     * @return
     */
    public int getMServiceUuidStartOffset() {
        return mServiceUuidStartOffset;
    }

    /**
     * see #mServiceUuidEndOffset
     * @return
     */
    public int getServiceUuidEndOffset() {
        return mServiceUuidEndOffset;
    }


    /**
     * Construct a Beacon from a Bluetooth LE packet collected by Android's Bluetooth APIs,
     * including the raw Bluetooth device info.
     *
     * timestampMs excluded for backward compatibility with older api consumers.
     *
     * @Deprecated New implementations should not use this method. It is not intended as a public
     * API and is subject to change or removal in the future.
     *
     * @param scanData The actual packet bytes
     * @param rssi The measured signal strength of the packet
     * @param device The Bluetooth device that was detected
     * @return An instance of a <code>Beacon</code>
     */
    @Deprecated
    public Beacon fromScanData(byte[] scanData, int rssi, BluetoothDevice device) {
        return fromScanData(scanData, rssi, device, System.currentTimeMillis(), new Beacon());
    }

    /**
     * Construct a Beacon from a Bluetooth LE packet collected by Android's Bluetooth APIs,
     * including the raw Bluetooth device info
     *
     * @param scanData The actual packet bytes
     * @param rssi The measured signal strength of the packet
     * @param device The Bluetooth device that was detected
     * @param timestampMs The timestamp in milliseconds of the scan execution
     * @return An instance of a <code>Beacon</code>
     */
    public Beacon fromScanData(byte[] scanData, int rssi, BluetoothDevice device, long timestampMs) {
        return fromScanData(scanData, rssi, device, timestampMs, new Beacon());
    }

    protected Beacon fromScanData(byte[] bytesToProcess, int rssi, BluetoothDevice device, long timestampMs, Beacon beacon) {
        BleAdvertisement advert = new BleAdvertisement(bytesToProcess);
        boolean parseSucceeded = false;
        ArrayList<Pdu> pdusToParse = new ArrayList<Pdu>();
        int startByte = 0;
        ArrayList<Identifier> identifiers = new ArrayList<Identifier>();
        ArrayList<Long> dataFields = new ArrayList<Long>();
        int txPower = 0;


        for (Pdu pdu: advert.getPdus()) {
            if ((pdu.getType() == Pdu.GATT_SERVICE_DATA_UUID_16_BIT_AD_TYPE && mServiceUuid != null) ||
                (pdu.getType() == Pdu.GATT_SERVICE_DATA_UUID_128_BIT_AD_TYPE && mServiceUuid128Bit.length == 16)  ||
                (pdu.getType() == Pdu.GATT_SERVICE_DATA_UUID_32_BIT_AD_TYPE && mServiceUuid128Bit.length == 4)  ||
                (pdu.getType() == Pdu.GATT_SERVICE_COMPLETE_UUID_128_BIT_AD_TYPE && mServiceUuid128Bit.length == 16)  ||
                pdu.getType() == Pdu.MANUFACTURER_DATA_AD_TYPE) {

                pdusToParse.add(pdu);
                if (LogManager.isVerboseLoggingEnabled()) {
                    LogManager.d(TAG, "Processing pdu type %02X: %s with startIndex: %d, endIndex: %d", pdu.getType(), bytesToHex(bytesToProcess), pdu.getStartIndex(), pdu.getEndIndex());
                }
            }
            else {
                if (LogManager.isVerboseLoggingEnabled()) {
                    LogManager.d(TAG, "Ignoring pdu type %02X", pdu.getType());
                }
            }
        }
        if (pdusToParse.size() == 0) {
            if (LogManager.isVerboseLoggingEnabled()) {
                LogManager.d(TAG, "No PDUs to process in this packet.");
            }
        }
        else {
            boolean parseFailed = false;
            for (Pdu pduToParse : pdusToParse) {
                byte[] serviceUuidBytes = null;
                byte[] typeCodeBytes = {};
                if (mMatchingBeaconTypeCodeEndOffset != null && mMatchingBeaconTypeCodeStartOffset >= 0) {
                    typeCodeBytes = longToByteArray(getMatchingBeaconTypeCode(), mMatchingBeaconTypeCodeEndOffset - mMatchingBeaconTypeCodeStartOffset + 1);
                }
                serviceUuidBytes = getServiceUuid128Bit();
                if (getServiceUuid() != null) {
                    serviceUuidBytes = longToByteArray(getServiceUuid(), mServiceUuidEndOffset - mServiceUuidStartOffset + 1, false);
                }
                startByte = pduToParse.getStartIndex();
                boolean patternFound = false;

                if (serviceUuidBytes.length == 0) {
                    if (mMatchingBeaconTypeCodeEndOffset != null) {
                        if (byteArraysMatch(bytesToProcess, startByte + mMatchingBeaconTypeCodeStartOffset, typeCodeBytes)) {
                            patternFound = true;
                        }
                    }
                }
                else {
                    boolean lengthIsExpected = false;
                    if (pduToParse.getType() == Pdu.GATT_SERVICE_DATA_UUID_128_BIT_AD_TYPE) {
                        if (serviceUuidBytes.length == 16) {
                            lengthIsExpected = true;
                        }
                    }
                    if (pduToParse.getType() == Pdu.GATT_SERVICE_COMPLETE_UUID_128_BIT_AD_TYPE) {
                        if (serviceUuidBytes.length == 16) {
                            lengthIsExpected = true;
                        }
                    }
                    if (pduToParse.getType() == Pdu.GATT_SERVICE_DATA_UUID_16_BIT_AD_TYPE) {
                        if (serviceUuidBytes.length == 2) {
                            lengthIsExpected = true;
                        }
                    }
                    if (pduToParse.getType() == Pdu.GATT_SERVICE_DATA_UUID_32_BIT_AD_TYPE) {
                        if (serviceUuidBytes.length == 4) {
                            lengthIsExpected = true;
                        }
                    }
                    if (lengthIsExpected) {
                        if (byteArraysMatch(bytesToProcess, startByte + mServiceUuidStartOffset, serviceUuidBytes)) {
                            if (mMatchingBeaconTypeCodeEndOffset != null) {
                                if (byteArraysMatch(bytesToProcess, startByte + mMatchingBeaconTypeCodeStartOffset, typeCodeBytes)) {
                                    patternFound = true;
                                }
                            }
                            else {
                                if (pduToParse.getType() == Pdu.GATT_SERVICE_DATA_UUID_16_BIT_AD_TYPE || pduToParse.getType() == Pdu.GATT_SERVICE_DATA_UUID_128_BIT_AD_TYPE || pduToParse.getType() == Pdu.GATT_SERVICE_DATA_UUID_32_BIT_AD_TYPE || pduToParse.getType() == Pdu.GATT_SERVICE_COMPLETE_UUID_128_BIT_AD_TYPE) {
                                    patternFound = true;
                                }
                            }

                        }
                    }
                }

                if (patternFound == false) {
                    // This is not a beacon
                    if (getServiceUuid() != null || getServiceUuid128Bit().length != 0) {
                        if (LogManager.isVerboseLoggingEnabled()) {
                            int offset = 0;
                            if (mMatchingBeaconTypeCodeStartOffset != null) {
                                offset = mMatchingBeaconTypeCodeStartOffset;
                            }
                            LogManager.d(TAG, "This is not a matching Beacon advertisement. Was expecting %s at offset %d and %s at offset %d.  "
                                            + "The bytes I see are: %s",
                                    byteArrayToString(serviceUuidBytes),
                                    startByte + mServiceUuidStartOffset,
                                    byteArrayToString(typeCodeBytes),
                                    startByte + offset,
                                    bytesToHex(bytesToProcess));
                        }
                    }
                    else {
                        if (LogManager.isVerboseLoggingEnabled()) {
                            LogManager.d(TAG, "This is not a matching Beacon advertisement. (Was expecting %s.  "
                                            + "The bytes I see are: %s", byteArrayToString(typeCodeBytes),
                                    bytesToHex(bytesToProcess));

                        }
                    }
                } else {
                    if (LogManager.isVerboseLoggingEnabled()) {
                        LogManager.d(TAG, "This is a recognized beacon advertisement -- %s seen",
                                byteArrayToString(typeCodeBytes));
                        LogManager.d(TAG, "Bytes are: %s", bytesToHex(bytesToProcess));
                    }
                }

                if (patternFound) {
                    if (bytesToProcess.length <= startByte+mLayoutSize && mAllowPduOverflow) {
                        // If the layout size is bigger than this PDU, and we allow overflow.  Make sure
                        // the byte buffer is big enough by zero padding the end so we don't try to read
                        // outside the byte array of the advertisement
                        if (LogManager.isVerboseLoggingEnabled()) {
                            LogManager.d(TAG, "Expanding buffer because it is too short to parse: "+bytesToProcess.length+", needed: "+(startByte+mLayoutSize));
                        }
                        bytesToProcess = ensureMaxSize(bytesToProcess, startByte+mLayoutSize);
                    }
                    for (int i = 0; i < mIdentifierEndOffsets.size(); i++) {
                        int endIndex = mIdentifierEndOffsets.get(i) + startByte;

                        if (endIndex > pduToParse.getEndIndex() && mIdentifierVariableLengthFlags.get(i)) {
                            if (LogManager.isVerboseLoggingEnabled()) {
                                LogManager.d(TAG, "Need to truncate identifier by "+(endIndex-pduToParse.getEndIndex()));
                            }
                            // If this is a variable length identifier, we truncate it to the size that
                            // is available in the packet
                            int start = mIdentifierStartOffsets.get(i) + startByte;
                            int end = pduToParse.getEndIndex()+1;
                            if (end <= start) {
                                LogManager.d(TAG, "PDU is too short for identifer.  Packet is malformed");
                                return null;
                            }
                            Identifier identifier = Identifier.fromBytes(bytesToProcess, start, end, mIdentifierLittleEndianFlags.get(i));
                            identifiers.add(identifier);
                        }
                        else if (endIndex > pduToParse.getEndIndex() && !mAllowPduOverflow) {
                            parseFailed = true;
                            if (LogManager.isVerboseLoggingEnabled()) {
                                LogManager.d(TAG, "Cannot parse identifier "+i+" because PDU is too short.  endIndex: " + endIndex + " PDU endIndex: " + pduToParse.getEndIndex());
                            }
                        }
                        else {
                            Identifier identifier = Identifier.fromBytes(bytesToProcess, mIdentifierStartOffsets.get(i) + startByte, endIndex+1, mIdentifierLittleEndianFlags.get(i));
                            identifiers.add(identifier);
                        }
                    }
                    for (int i = 0; i < mDataEndOffsets.size(); i++) {
                        int endIndex = mDataEndOffsets.get(i) + startByte;
                        if (endIndex > pduToParse.getEndIndex() && !mAllowPduOverflow) {
                            if (LogManager.isVerboseLoggingEnabled()) {
                                LogManager.d(TAG, "Cannot parse data field "+i+" because PDU is too short.  endIndex: " + endIndex + " PDU endIndex: " + pduToParse.getEndIndex()+".  Setting value to 0");
                            }
                            dataFields.add(new Long(0l));
                        }
                        else {
                            String dataString = byteArrayToFormattedString(bytesToProcess, mDataStartOffsets.get(i) + startByte, endIndex, mDataLittleEndianFlags.get(i));
                            dataFields.add(Long.decode(dataString));
                        }
                    }

                    if (mPowerStartOffset != null) {
                        int endIndex = mPowerEndOffset + startByte;
                        try {
                            if (endIndex > pduToParse.getEndIndex() && !mAllowPduOverflow) {
                                parseFailed = true;
                                if (LogManager.isVerboseLoggingEnabled()) {
                                    LogManager.d(TAG, "Cannot parse power field because PDU is too short.  endIndex: " + endIndex + " PDU endIndex: " + pduToParse.getEndIndex());
                                }
                            }
                            else {
                                String powerString = byteArrayToFormattedString(bytesToProcess, mPowerStartOffset + startByte, mPowerEndOffset + startByte, false);
                                txPower = Integer.parseInt(powerString)+mDBmCorrection;
                                // make sure it is a signed integer
                                if (txPower > 127) {
                                    txPower -= 256;
                                }
                            }
                        }
                        catch (NumberFormatException e1) {
                            // keep default value
                        }
                        catch (NullPointerException e2) {
                            // keep default value
                        }
                    }
                    else {
                        if (mDBmCorrection != null) {
                            txPower = mDBmCorrection;
                        }
                    }
                    if (!parseFailed) {
                        parseSucceeded = true;
                        // exit processing PDUs on the first beacon we find.  Only one beacon per advertisement!
                        break;
                    }
                }
            }
        }

        if (parseSucceeded) {
            int beaconTypeCode = -1;
            if (mMatchingBeaconTypeCodeEndOffset != null) {
                String beaconTypeString = byteArrayToFormattedString(bytesToProcess, mMatchingBeaconTypeCodeStartOffset+startByte, mMatchingBeaconTypeCodeEndOffset+startByte, false);
                beaconTypeCode = Integer.parseInt(beaconTypeString);
            }

            int manufacturer = 0;
            String manufacturerString = byteArrayToFormattedString(bytesToProcess, startByte, startByte+1, true);
            manufacturer = Integer.parseInt(manufacturerString);

            String macAddress = null;
            String name = null;
            if (device != null) {
                macAddress = device.getAddress();
                try {
                  name = device.getName();
                }
                catch (SecurityException e) {
                  LogManager.d(TAG,"Cannot read device name without Manifest.permission.BLUETOOTH_CONNECT");
                }
            }

            beacon.mIdentifiers = identifiers;
            beacon.mDataFields = dataFields;
            beacon.mRssi = rssi;
            beacon.mBeaconTypeCode = beaconTypeCode;
            if (mServiceUuid != null) {
                beacon.mServiceUuid = (int) mServiceUuid.longValue();
            }
            else {
                beacon.mServiceUuid = -1;
            }

            beacon.mBluetoothAddress = macAddress;
            beacon.mBluetoothName= name;
            beacon.mManufacturer = manufacturer;
            beacon.mParserIdentifier = mIdentifier;
            beacon.mMultiFrameBeacon = extraParsers.size() > 0 || mExtraFrame;
            beacon.mFirstCycleDetectionTimestamp = timestampMs;
            beacon.mLastCycleDetectionTimestamp = timestampMs;
            beacon.mLastPacketRawBytes = bytesToProcess;
            beacon.mTxPower = txPower;
            return beacon;
        }
        else {
            return null;
        }
    }

    /**
     * Get BLE advertisement bytes for a Beacon
     * @param beacon the beacon containing the data to be transmitted
     * @return the byte array of the advertisement
     */
    @TargetApi(Build.VERSION_CODES.GINGERBREAD)
    public byte[] getBeaconAdvertisementData(Beacon beacon) {
        byte[] advertisingBytes;

        if (beacon.getIdentifiers().size() != getIdentifierCount()) {
            throw new IllegalArgumentException("Beacon has "+beacon.getIdentifiers().size()+" identifiers but format requires "+getIdentifierCount());
        }

        int lastIndex = -1;
        if (mMatchingBeaconTypeCodeEndOffset != null && mMatchingBeaconTypeCodeEndOffset > lastIndex) {
            lastIndex = mMatchingBeaconTypeCodeEndOffset;
        }
        if (mPowerEndOffset != null && mPowerEndOffset > lastIndex) {
            lastIndex = mPowerEndOffset;
        }
        for (int identifierNum = 0; identifierNum < this.mIdentifierEndOffsets.size(); identifierNum++) {
            if (this.mIdentifierEndOffsets.get(identifierNum) != null && this.mIdentifierEndOffsets.get(identifierNum) > lastIndex) {
                lastIndex = this.mIdentifierEndOffsets.get(identifierNum);
            }
        }
        for (int identifierNum = 0; identifierNum < this.mDataEndOffsets.size(); identifierNum++) {
            if (this.mDataEndOffsets.get(identifierNum) != null && this.mDataEndOffsets.get(identifierNum) > lastIndex) {
                lastIndex = this.mDataEndOffsets.get(identifierNum);
            }
        }

        // we must adjust the lastIndex to account for variable length identifiers, if there are any.
        int adjustedIdentifiersLength = 0;
        for (int identifierNum = 0; identifierNum < this.mIdentifierStartOffsets.size(); identifierNum++) {
            if (mIdentifierVariableLengthFlags.get(identifierNum)) {
                int declaredIdentifierLength = (this.mIdentifierEndOffsets.get(identifierNum) - this.mIdentifierStartOffsets.get(identifierNum)+1);
                int actualIdentifierLength = beacon.getIdentifier(identifierNum).getByteCount();
                adjustedIdentifiersLength += actualIdentifierLength;
                adjustedIdentifiersLength -= declaredIdentifierLength;
            }
        }
        lastIndex += adjustedIdentifiersLength;

        int serviceUuidByteLength = 0;

        int prefixLength = 2; // 2 bytes for manufacturer code and 16 bit service uuid
        if (mServiceUuid128Bit != null && mServiceUuid128Bit.length > 0) {
            serviceUuidByteLength = mServiceUuidEndOffset - mServiceUuidStartOffset + 1;
            prefixLength = serviceUuidByteLength; // 4/16 bytes for 32/128 bit service uuid serviceUuid
        }

        advertisingBytes = new byte[lastIndex+1-prefixLength];
        if (mMatchingBeaconTypeCodeEndOffset != null) {
            long beaconTypeCode = this.getMatchingBeaconTypeCode();
            // set type code
            for (int index = this.mMatchingBeaconTypeCodeStartOffset; index <= this.mMatchingBeaconTypeCodeEndOffset; index++) {
                byte value = (byte) (this.getMatchingBeaconTypeCode() >> (8*(this.mMatchingBeaconTypeCodeEndOffset-index)) & 0xff);
                advertisingBytes[index-prefixLength] = value;
            }
        }

        // set identifiers
        for (int identifierNum = 0; identifierNum < this.mIdentifierStartOffsets.size(); identifierNum++) {
            byte[] identifierBytes = beacon.getIdentifier(identifierNum).toByteArrayOfSpecifiedEndianness(!this.mIdentifierLittleEndianFlags.get(identifierNum));

            // If the identifier we are trying to stuff into the space is different than the space available
            // adjust it
            if (identifierBytes.length < getIdentifierByteCount(identifierNum)) {
                if (!mIdentifierVariableLengthFlags.get(identifierNum)) {
                    // Pad it, but only if this is not a variable length identifier
                    if (mIdentifierLittleEndianFlags.get(identifierNum)) {
                        // this is little endian.  Pad at the end of the array
                        identifierBytes = Arrays.copyOf(identifierBytes,getIdentifierByteCount(identifierNum));
                    }
                    else {
                        // this is big endian.  Pad at the beginning of the array
                        byte[] newIdentifierBytes = new byte[getIdentifierByteCount(identifierNum)];
                        System.arraycopy(identifierBytes, 0, newIdentifierBytes, getIdentifierByteCount(identifierNum)-identifierBytes.length, identifierBytes.length);
                        identifierBytes = newIdentifierBytes;
                    }
                }
                LogManager.d(TAG, "Expanded identifier because it is too short.  It is now: "+byteArrayToString(identifierBytes));
            }
            else if (identifierBytes.length > getIdentifierByteCount(identifierNum)) {
                if (mIdentifierLittleEndianFlags.get(identifierNum)) {
                    // Truncate it at the beginning for big endian
                    identifierBytes = Arrays.copyOfRange(identifierBytes, getIdentifierByteCount(identifierNum)-identifierBytes.length, getIdentifierByteCount(identifierNum));
                }
                else {
                    // Truncate it at the end for little endian
                    identifierBytes = Arrays.copyOf(identifierBytes,getIdentifierByteCount(identifierNum));
                }
                LogManager.d(TAG, "Truncated identifier because it is too long.  It is now: "+byteArrayToString(identifierBytes));
            }
            else {
                LogManager.d(TAG, "Identifier size is just right: "+byteArrayToString(identifierBytes));
            }
            for (int index = this.mIdentifierStartOffsets.get(identifierNum); index <= this.mIdentifierStartOffsets.get(identifierNum)+identifierBytes.length-1; index ++) {
                advertisingBytes[index-prefixLength] = (byte) identifierBytes[index-this.mIdentifierStartOffsets.get(identifierNum)];
            }
        }

        // set power
        if (this.mPowerStartOffset != null && this.mPowerEndOffset != null  && this.mPowerStartOffset >= 2) {
            for (int index = this.mPowerStartOffset; index <= this.mPowerEndOffset; index ++) {
                advertisingBytes[index-prefixLength] = (byte) (beacon.getTxPower() >> (8*(index - this.mPowerStartOffset)) & 0xff);
            }
        }

        // set data fields
        for (int dataFieldNum = 0; dataFieldNum < this.mDataStartOffsets.size(); dataFieldNum++) {
            long dataField = beacon.getDataFields().get(dataFieldNum);
            int dataFieldLength = this.mDataEndOffsets.get(dataFieldNum) - this.mDataStartOffsets.get(dataFieldNum);
            for (int index = 0; index <= dataFieldLength; index ++) {
                int endianCorrectedIndex = index;
                if (!this.mDataLittleEndianFlags.get(dataFieldNum)) {
                    endianCorrectedIndex = dataFieldLength-index;
                }
                advertisingBytes[this.mDataStartOffsets.get(dataFieldNum)-prefixLength+endianCorrectedIndex] = (byte) (dataField >> (8*index) & 0xff);
            }
        }
        return advertisingBytes;
    }

    public BeaconParser setMatchingBeaconTypeCode(Long typeCode) {
        mMatchingBeaconTypeCode = typeCode;
        return this;
    }

    /**
     * Caclculates the byte size of the specified identifier in this format
     * @param identifierNum
     * @return bytes
     */
    public int getIdentifierByteCount(int identifierNum) {
        return mIdentifierEndOffsets.get(identifierNum) - mIdentifierStartOffsets.get(identifierNum) + 1;
    }

    /**
     * @return the number of identifiers in this beacon format
     */
    public int getIdentifierCount() {
        return mIdentifierStartOffsets.size();
    }

    /**
     * @return the number of data fields in this beacon format
     */
    public int getDataFieldCount() {
        return mDataStartOffsets.size();
    }

    /**
     * @return the layout string for the parser
     */
    public String getLayout() {
        return mBeaconLayout;
    }

    /**
     * @return the correction value in dBm to apply to the calibrated txPower to get a 1m calibrated value.
     * Some formats like Eddystone use a 0m calibrated value, which requires this correction
     */
    public int getPowerCorrection() { return mDBmCorrection; }

    protected static String bytesToHex(byte[] bytes) {
        char[] hexChars = new char[bytes.length * 2];
        int v;
        for ( int j = 0; j < bytes.length; j++ ) {
            v = bytes[j] & 0xFF;
            hexChars[j * 2] = HEX_ARRAY[v >>> 4];
            hexChars[j * 2 + 1] = HEX_ARRAY[v & 0x0F];
        }
        return new String(hexChars);
    }

    public static class BeaconLayoutException extends RuntimeException {
        public BeaconLayoutException(String s) {
        super(s);
        }
    }

    public static byte[] longToByteArray(long longValue, int length) {
        return longToByteArray(longValue, length, true);
    }

    public static byte[] longToByteArray(long longValue, int length, boolean bigEndian) {
        byte[] array = new byte[length];
        for (int i = 0; i < length; i++){
            int adjustedI = bigEndian ? i : length - i -1;
            long mask = 0xffl << (length-adjustedI-1)*8;
            long shift = (length-adjustedI-1)*8;
            long value = ((longValue & mask)  >> shift);
            array[i] = (byte) value;
        }
        return array;
    }
    private int calculateLayoutSize() {
        int lastEndOffset = 0;
        if (mIdentifierEndOffsets != null) {
            for (int endOffset : mIdentifierEndOffsets) {
                if (endOffset > lastEndOffset) {
                    lastEndOffset = endOffset;
                }
            }
        }
        if (mDataEndOffsets != null) {
            for (int endOffset : mDataEndOffsets) {
                if (endOffset > lastEndOffset) {
                    lastEndOffset = endOffset;
                }
            }
        }
        if (mPowerEndOffset != null && mPowerEndOffset > lastEndOffset ) {
            lastEndOffset = mPowerEndOffset;
        }
        if (mServiceUuidEndOffset != null && mServiceUuidEndOffset > lastEndOffset) {
            lastEndOffset = mServiceUuidEndOffset;
        }
        return lastEndOffset+1;
    }

    private boolean byteArraysMatch(byte[] source, int offset, byte[] expected) {
        int length = expected.length;
        if (source.length - offset < length) {
            return false;
        }
        for (int i = 0; i <  length; i++) {
            if (source[offset + i] != expected[i]) {
                return false;
            }
        }
        return true;
    }

    private String byteArrayToString(byte[] bytes) {
        StringBuilder sb = new StringBuilder();
        for (int i = 0; i < bytes.length; i++) {
            sb.append(String.format("%02x", bytes[i]));
            sb.append(" ");
        }
        return sb.toString().trim();
    }

    private String byteArrayToFormattedString(byte[] byteBuffer, int startIndex, int endIndex, boolean littleEndian) {
        byte[] bytes = new byte[endIndex-startIndex+1];
        if (littleEndian) {
            for (int i = 0; i <= endIndex-startIndex; i++) {
                bytes[i] = byteBuffer[startIndex+bytes.length-1-i];
            }
        }
        else {
            for (int i = 0; i <= endIndex-startIndex; i++) {
                bytes[i] = byteBuffer[startIndex+i];
            }
        }


        int length = endIndex-startIndex +1;
        // We treat a 1-4 byte number as decimal string
        if (length < 5) {
            long number = 0l;
            for (int i = 0; i < bytes.length; i++)  {
                long byteValue = (long) (bytes[bytes.length - i-1] & 0xff);
                long positionValue = (long) Math.pow(256.0,i*1.0);
                long calculatedValue =  (byteValue * positionValue);
                number += calculatedValue;
            }
            return Long.toString(number);
        }

        // We treat a 7+ byte number as a hex string
        String hexString = bytesToHex(bytes);

        // And if it is a 12 byte number we add dashes to it to make it look like a standard UUID
        if (bytes.length == 16) {
            StringBuilder sb = new StringBuilder();
            sb.append(hexString.substring(0,8));
            sb.append("-");
            sb.append(hexString.substring(8,12));
            sb.append("-");
            sb.append(hexString.substring(12,16));
            sb.append("-");
            sb.append(hexString.substring(16,20));
            sb.append("-");
            sb.append(hexString.substring(20,32));
            return sb.toString();
        }
        return "0x"+hexString;
    }

    @TargetApi(Build.VERSION_CODES.GINGERBREAD)
    private byte[] ensureMaxSize(byte[] array, int requiredLength) {
        if (array.length >= requiredLength) {
            return array;
        }
        return Arrays.copyOf(array, requiredLength);
    }

    @Override
    public int hashCode() {
        return Arrays.hashCode(new Object[] {
                mMatchingBeaconTypeCode,
                mIdentifierStartOffsets,
                mIdentifierEndOffsets,
                mIdentifierLittleEndianFlags,
                mDataStartOffsets,
                mDataEndOffsets,
                mDataLittleEndianFlags,
                mIdentifierVariableLengthFlags,
                mMatchingBeaconTypeCodeStartOffset,
                mMatchingBeaconTypeCodeEndOffset,
                mServiceUuidStartOffset,
                mServiceUuidEndOffset,
                mServiceUuid,
                mServiceUuid128Bit,
                mExtraFrame,
                mPowerStartOffset,
                mPowerEndOffset,
                mDBmCorrection,
                mLayoutSize,
                mAllowPduOverflow,
                mIdentifier,
                mHardwareAssistManufacturers,
                extraParsers
            }
        );
    }

    @Override
    public boolean equals(Object o) {
        BeaconParser that = null;
        try {
            that = (BeaconParser) o;
            if (that.mBeaconLayout != null && that.mBeaconLayout.equals(this.mBeaconLayout)) {
                if (that.mIdentifier != null && that.mIdentifier.equals(this.mIdentifier)) {
                    return true;
                }
            }
        }
        catch (ClassCastException e ) { }
        return false;
    }

    @Override
    public String toString() {
        if (mIdentifier == null) {
            return mBeaconLayout;
        }
        return mIdentifier + "~" + mBeaconLayout;
    }

    /**
     * Creates a BeaconParser instance from a string in the format <identifier>~<layout>
     * @param string the string to parse
     * @return BeaconParser
     */
    public static BeaconParser fromString(String string) {
        String[] parts = string.split("~");
        if (parts.length != 2) {
            return new BeaconParser().setBeaconLayout(string);
        }
        String identifier = parts[0];
        String layout = parts[1];
        return new BeaconParser(identifier).setBeaconLayout(layout);
    }

}
