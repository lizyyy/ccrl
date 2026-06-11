package org.altbeacon.beacon;

import android.annotation.TargetApi;
import android.os.Build;

import org.altbeacon.beacon.logging.LogManager;

import java.io.Serializable;
import java.nio.ByteBuffer;
import java.nio.LongBuffer;
import java.util.Arrays;
import java.util.UUID;
import java.util.regex.Pattern;

/**
 * Encapsulates a beacon identifier of arbitrary byte length.
 * It can encapsulate an identifier that is a 16-byte UUID, or an integer.
 *
 * <p>Instances of this class are immutable, so those can be shared without problem between threads.
 *
 * <p>The value is internally stored as a byte array.
 *
 * <h3>Choosing the right factory method</h3>
 * <table border="1" cellpadding="4">
 *   <tr><th>Method</th><th>When to use</th><th>Input</th><th>Byte length</th></tr>
 *   <tr>
 *     <td>{@link #fromUuid(java.util.UUID)}</td>
 *     <td><b>Recommended</b> for 128-bit beacon UUIDs (e.g.&nbsp;iBeacon proximity UUID).
 *         Type-safe and avoids string-parsing pitfalls.</td>
 *     <td>{@link java.util.UUID}</td>
 *     <td>16</td>
 *   </tr>
 *   <tr>
 *     <td>{@link #fromInt(int)}</td>
 *     <td>Major / minor values or any small identifier in the range 0&ndash;65535.</td>
 *     <td>{@code int} (0&ndash;65535)</td>
 *     <td>2</td>
 *   </tr>
 *   <tr>
 *     <td>{@link #fromBytes(byte[], int, int, boolean)}</td>
 *     <td>Raw advertisement bytes, BLE scan records, or any binary source.</td>
 *     <td>{@code byte[]}</td>
 *     <td>variable</td>
 *   </tr>
 *   <tr>
 *     <td>{@link #fromLong(long, int)}</td>
 *     <td>Numeric identifier that needs a specific byte width other than 2.</td>
 *     <td>{@code long} + desired byte length</td>
 *     <td>caller-specified</td>
 *   </tr>
 *   <tr>
 *     <td>{@link #parse(String)}</td>
 *     <td>User input, configuration files, or deserialization where the format
 *         is not known at compile time. <em>Note:</em> for historical reasons this
 *         method accepts UUID strings without dashes; new code should prefer
 *         {@link #fromUuid(java.util.UUID)} for type safety.</td>
 *     <td>{@link String}</td>
 *     <td>depends on format</td>
 *   </tr>
 * </table>
 */
public class Identifier implements Comparable<Identifier>, Serializable {
    private static final Pattern HEX_PATTERN = Pattern.compile("^0x[0-9A-Fa-f]*$");
    private static final Pattern HEX_PATTERN_NO_PREFIX = Pattern.compile("^[0-9A-Fa-f]*$");
    private static final Pattern DECIMAL_PATTERN = Pattern.compile("^0|[1-9][0-9]*$");
    // BUG: Dashes in UUIDs are not optional!
    private static final Pattern UUID_PATTERN = Pattern.compile("^[0-9A-Fa-f]{8}-?[0-9A-Fa-f]{4}-?[0-9A-Fa-f]{4}-?[0-9A-Fa-f]{4}-?[0-9A-Fa-f]{12}$");
    private static final int MAX_INTEGER = 65535;

    private final byte[] mValue;

    /**
     * Takes the passed string and tries to figure out what format it is in,
     * then turns the string into plain bytes and constructs an Identifier.
     *
     * <p><b>Historical compatibility note:</b> this method accepts UUID strings
     * <em>with or without</em> dashes (e.g.&nbsp;both
     * {@code "2f234454-cf6d-4a0f-adf2-f4911ba9ffa6"} and
     * {@code "2f234454cf6d4a0fadf2f4911ba9ffa6"}).  Dash-less UUIDs are
     * technically invalid per RFC&nbsp;4122, but the behaviour is retained for
     * backward compatibility.  <strong>New code should prefer
     * {@link #fromUuid(java.util.UUID)}</strong>, which is type-safe and
     * avoids ambiguity with plain hexadecimal strings.
     *
     * <p>Allowed formats (tried in order):
     * <ol>
     *   <li><b>Hex with {@code 0x} prefix</b> &ndash; e.g. {@code "0x000000000003"} (variable length)</li>
     *   <li><b>UUID</b> &ndash; e.g. {@code "2F234454-CF6D-4A0F-ADF2-F4911BA9FFA6"} (16&nbsp;bytes)</li>
     *   <li><b>Decimal</b> &ndash; e.g. {@code "1337"} (2&nbsp;bytes, 0&ndash;65535)</li>
     *   <li><b>Hex without prefix</b> &ndash; e.g. {@code "abcd"} (variable length)</li>
     * </ol>
     *
     * <p><b>Example usage:</b>
     * <pre>{@code
     * // UUID string (dashes recommended)
     * Identifier uuid = Identifier.parse("2F234454-CF6D-4A0F-ADF2-F4911BA9FFA6");
     *
     * // Decimal major / minor value
     * Identifier major = Identifier.parse("12345");
     *
     * // Hex-encoded identifier
     * Identifier hex = Identifier.parse("0x01020304");
     * }</pre>
     *
     * @param  stringValue string to parse; must not be {@code null}
     * @return             Identifier representing the specified value
     * @throws             IllegalArgumentException if the string cannot be parsed
     * @throws             NullPointerException if {@code stringValue} is {@code null}
     * @see                #fromUuid(java.util.UUID)
     * @see                <a href="https://www.ietf.org/rfc/rfc4122.txt">RFC 4122 &ndash; UUID format</a>
     */
    public static Identifier parse(String stringValue) {
       return parse(stringValue, -1);
    }

    /**
     * Variant of {@link #parse(String)} that allows specifying the desired byte length of
     * the resulting identifier.  When the parsed value is shorter than {@code desiredByteLength}
     * it is zero-padded on the left; when longer it is truncated from the left.
     *
     * <p><b>Example:</b>
     * <pre>{@code
     * // Force an 8-byte identifier from a decimal value
     * Identifier id = Identifier.parse("10", 8);
     * // id.toString() -> "0x000000000000000a"
     * }</pre>
     *
     * @param stringValue       string to parse; must not be {@code null}
     * @param desiredByteLength desired byte length of the result (&le;&nbsp;0 means auto-detect)
     * @return                  Identifier representing the specified value
     * @see #parse(String)
     */
    public static Identifier parse(String stringValue, int desiredByteLength) {
        if (stringValue == null) {
            return null;
        }

        if (HEX_PATTERN.matcher(stringValue).matches()) {
            return parseHex(stringValue.substring(2), desiredByteLength);
        }

        if (UUID_PATTERN.matcher(stringValue).matches()) {
            return parseHex(stringValue.replace("-", ""), desiredByteLength);
        }

        if (DECIMAL_PATTERN.matcher(stringValue).matches()) {
            int value = -1;
            try {
                value = Integer.valueOf(stringValue);
            }
            catch (Throwable t) {
                throw new IllegalArgumentException("Unable to parse Identifier in decimal format.", t);
            }
            if (desiredByteLength <= 0 || desiredByteLength == 2) {
                return fromInt(value);
            }
            else {
                return fromLong(value, desiredByteLength);
            }
        }

        if (HEX_PATTERN_NO_PREFIX.matcher(stringValue).matches()) {
            return parseHex(stringValue, desiredByteLength);
        }

        throw new IllegalArgumentException("Unable to parse Identifier.");
    }

    private static Identifier parseHex(String identifierString, int desiredByteLength) {
        String str = identifierString.length() % 2 == 0 ? "" : "0";
        str += identifierString.toUpperCase();
        if (desiredByteLength > 0 && desiredByteLength < str.length()/2) {
            str = str.substring(str.length() - desiredByteLength * 2);
        }
        if (desiredByteLength > 0 && desiredByteLength > str.length()/2) {
            int extraCharsToAdd = desiredByteLength*2 - str.length();
            StringBuilder sb = new StringBuilder();
            while (sb.length() < extraCharsToAdd) {
                sb.append("0");
            }
            str = sb.toString()+str;
        }

        byte[] result = new byte[str.length() / 2];
        for (int i = 0; i < result.length; i++) {
            result[i] = (byte)(Integer.parseInt(str.substring(i * 2, i * 2 + 2), 16) & 0xFF);
        }
        return new Identifier(result);
    }

    /**
     * Creates an Identifier backed by an array of the specified byte length.
     *
     * <p>The long value is stored in big-endian order and, if necessary,
     * zero-padded on the left to fill {@code desiredByteLength} bytes.
     *
     * <p><b>Example:</b>
     * <pre>{@code
     * Identifier id = Identifier.fromLong(0xFF, 4);
     * // id.toString() -> "0x000000ff"
     * // id.getByteCount() -> 4
     * }</pre>
     *
     * @param longValue         the numeric value to store
     * @param desiredByteLength the desired byte length of the result; must be &gt;&nbsp;0
     * @return an Identifier of exactly {@code desiredByteLength} bytes
     * @throws IllegalArgumentException if {@code desiredByteLength} is negative
     */
    public static Identifier fromLong(long longValue, int desiredByteLength) {
        if (desiredByteLength < 0) {
            throw new IllegalArgumentException("Identifier length must be > 0.");
        }
        byte[] newValue = new byte[desiredByteLength];
        for (int i = desiredByteLength-1; i >= 0; i--) {
            newValue[i] = (byte) (longValue & 0xff);
            longValue = longValue >> 8;
        }
        return new Identifier(newValue);
    }

    /**
     * Creates an Identifier backed by a two-byte array (big endian).
     *
     * <p>Use this for iBeacon major / minor values or any small numeric
     * identifier in the range 0&ndash;65535.
     *
     * <p><b>Example:</b>
     * <pre>{@code
     * Identifier major = Identifier.fromInt(1);
     * Identifier minor = Identifier.fromInt(65534);
     * // major.toInt() -> 1
     * // minor.toInt() -> 65534
     * }</pre>
     *
     * @param intValue an integer between 0 and 65535 (inclusive)
     * @return         a 2-byte Identifier with the specified value
     * @throws         IllegalArgumentException if {@code intValue} is outside 0&ndash;65535
     */
    public static Identifier fromInt(int intValue) {
        if (intValue < 0 || intValue > MAX_INTEGER) {
            throw new IllegalArgumentException("Identifiers can only be constructed from integers between 0 and " + MAX_INTEGER + " (inclusive).");
        }

        byte[] newValue = new byte[2];

        newValue[0] = (byte) (intValue >> 8);
        newValue[1] = (byte) (intValue);

        return new Identifier(newValue);
    }

    /**
     * Creates an Identifier from a sub-range of the specified byte array.
     *
     * <p>This is the right choice when you already have raw bytes &mdash;
     * for example from a BLE scan record or a binary protocol.  The bytes
     * are copied, so the source array can be safely reused afterwards.
     *
     * <p><b>Example:</b>
     * <pre>{@code
     * // BLE advertisement bytes (little-endian on the wire)
     * byte[] scanRecord = new byte[] {(byte) 0xA6, (byte) 0xFF, 0x12, 0x25};
     * Identifier id = Identifier.fromBytes(scanRecord, 0, scanRecord.length, true);
     * // id.toString() -> "0x25120100" (reversed to big-endian internally)
     *
     * // Already big-endian data
     * byte[] payload = new byte[] {0x01, 0x02, 0x03};
     * Identifier id2 = Identifier.fromBytes(payload, 0, payload.length, false);
     * // id2.toString() -> "0x010203"
     * }</pre>
     *
     * @param bytes        array to copy from; must not be {@code null}
     * @param start        the start index, inclusive
     * @param end          the end index, exclusive
     * @param littleEndian {@code true} if the source bytes are in little-endian order
     *                     (they will be reversed internally to big-endian)
     * @return a new Identifier containing a copy of the specified range
     * @throws NullPointerException           if {@code bytes} is {@code null}
     * @throws ArrayIndexOutOfBoundsException if {@code start} or {@code end}
     *         are outside the bounds of the array
     * @throws IllegalArgumentException       if {@code start > end}
     */
    @TargetApi(Build.VERSION_CODES.GINGERBREAD)
    public static Identifier fromBytes(byte[] bytes, int start, int end, boolean littleEndian) {
        if (bytes == null) {
            throw new NullPointerException("Identifiers cannot be constructed from null pointers but \"bytes\" is null.");
        }
        if (start < 0 || start > bytes.length) {
            throw new ArrayIndexOutOfBoundsException("start < 0 || start > bytes.length");
        }
        if (end > bytes.length) {
            throw new ArrayIndexOutOfBoundsException("end > bytes.length");
        }
        if (start > end) {
            throw new IllegalArgumentException("start > end");
        }

        byte[] byteRange = Arrays.copyOfRange(bytes, start, end);
        if (littleEndian) {
            reverseArray(byteRange);
        }
        return new Identifier(byteRange);
    }

    /**
     * Transforms a {@link java.util.UUID} into an Identifier.
     *
     * <p>This is the <b>recommended</b> way to create a 16-byte UUID identifier.
     * Unlike {@link #parse(String)}, this method works directly with the
     * underlying 128&nbsp;bits of the UUID object &mdash; no string parsing,
     * no ambiguity with dash-less formats, and no risk of misinterpretation.
     *
     * <p><b>Example:</b>
     * <pre>{@code
     * UUID proximityUuid = UUID.fromString("2f234454-cf6d-4a0f-adf2-f4911ba9ffa6");
     * Identifier id = Identifier.fromUuid(proximityUuid);
     * // id.toUuid().equals(proximityUuid) -> true
     * }</pre>
     *
     * @param uuid the UUID value; must not be {@code null}
     * @return     a 16-byte Identifier representing the UUID
     * @throws    NullPointerException if {@code uuid} is {@code null}
     */
    public static Identifier fromUuid(UUID uuid) {
        ByteBuffer buf = ByteBuffer.allocate(16);
        buf.putLong(uuid.getMostSignificantBits());
        buf.putLong(uuid.getLeastSignificantBits());
        return new Identifier(buf.array());
    }

    /**
     * Creates a new copy of the specified Identifier.
     * @param identifier identifier to copy
     * @deprecated objects of this class are immutable and therefore don't have to be cloned when
     * used from multiple threads
     */
    @Deprecated
    public Identifier(Identifier identifier) {
        if (identifier == null) {
            throw new NullPointerException("Identifiers cannot be constructed from null pointers but \"identifier\" is null.");
        }
        mValue = identifier.mValue;
    }

    /**
     * Creates a new instance of Identifier
     * @param value value to use. This value isn't copied, so don't change the value after using it to create an instance!
     */
    protected Identifier(byte[] value) {
        if (value == null) {
            throw new NullPointerException("Identifiers cannot be constructed from null pointers but \"value\" is null.");
        }
        this.mValue = value;
    }

    /**
     * Represents the value as a String. The output varies based on the length of the value.
     * <ul><li>When the value is 2 bytes long: decimal, for example 6536
     * <li>When the value is 16 bytes long: uuid, for example 2f234454-cf6d-4a0f-adf2-f4911ba9ffa6
     * <li>Else: hexadecimal prefixed with <code>0x</code>, for example 0x0012ab</ul>
     * @return string representation of the current value
     */
    public String toString() {
        // Note:  the toString() method is also used for serialization and deserialization.  So
        // toString() and parse() must always return objects that return true when you call equals()
        if (mValue.length == 2) {
            return Integer.toString(toInt());
        }
        if (mValue.length == 16) {
            return toUuid().toString();
        }
        return toHexString();
    }

    /**
     * Represents the value as an <code>int</code>.
     * @return value represented as int
     * @throws java.lang.UnsupportedOperationException when value length is longer than 2
     */
    public int toInt() {
        if (mValue.length > 2) {
            throw new UnsupportedOperationException("Only supported for Identifiers with max byte length of 2");
        }
        int result = 0;

        for (int i = 0; i < mValue.length; i++) {
            result |= (mValue[i] & 0xFF) << ((mValue.length - i - 1) * 8);
        }

        return result;
    }

    /**
     * Converts identifier to a byte array
     * @param bigEndian true if bytes are MSB first
     * @return a new byte array with a copy of the value
     */
    @TargetApi(Build.VERSION_CODES.GINGERBREAD)
    public byte[] toByteArrayOfSpecifiedEndianness(boolean bigEndian) {
        byte[] copy = Arrays.copyOf(mValue, mValue.length);

        if (!bigEndian) {
            reverseArray(copy);
        }

        return copy;
    }

    private static void reverseArray(byte[] bytes) {
        for (int i = 0; i < bytes.length / 2; i++) {
            int mirroredIndex = bytes.length - i - 1;
            byte tmp = bytes[i];
            bytes[i] = bytes[mirroredIndex];
            bytes[mirroredIndex] = tmp;
        }
    }

    /**
     * Returns the byte length of this identifier.
     * @return length of identifier
     */
    public int getByteCount() {
        return mValue.length;
    }

    @Override
    public int hashCode() {
        return Arrays.hashCode(mValue);
    }

    /**
     * Returns whether both Identifiers contain equal value. This is the case when the value is the same
     * and has the same length
     * @param that object to compare to
     * @return whether that equals this
     */
    @Override
    public boolean equals(Object that) {
        if (!(that instanceof Identifier)) {
            return false;
        }
        Identifier thatIdentifier = (Identifier) that;
        return Arrays.equals(mValue, thatIdentifier.mValue);
    }

    private static final char[] HEX_DIGITS = {'0', '1', '2', '3', '4', '5', '6', '7', '8', '9', 'a', 'b', 'c', 'd', 'e', 'f'};

    /**
     * Represents the value as a hexadecimal String. The String is prefixed with <code>0x</code>. For example 0x0034ab
     * @return value as hexadecimal String
     */
    public String toHexString() {
        final int l = mValue.length;
        final char[] out = new char[l*2+2];
        out[0] = '0';
        out[1] = 'x';
        for( int i=0,j=2; i<l; i++ ){
            out[j++] = HEX_DIGITS[(0xF0 & mValue[i]) >>> 4];
            out[j++] = HEX_DIGITS[0x0F & mValue[i]];
        }
        String s = new String(out);
        return s;
    }

    /**
     * Returns the value of this Identifier in UUID format. For example 2f234454-cf6d-4a0f-adf2-f4911ba9ffa6
     * @deprecated Replaced by stronger typed variant.
     *    This mathod returns a string, therefore does not offer type safety on
     *    the UUID per se. It was replaced by {@link #toUuid()}.
     * @return value in UUID format
     * @throws UnsupportedOperationException when value length is not 16 bytes
     */
    @Deprecated
    public String toUuidString() {
        return toUuid().toString();
    }

    /**
     * Gives you the Identifier as a UUID if possible.
     *
     * @throws UnsupportedOperationException if the byte array backing this Identifier is not exactly
     *         16 bytes long.
     */
    public UUID toUuid() {
        if (mValue.length != 16) {
            throw new UnsupportedOperationException("Only Identifiers backed by a byte array with length of exactly 16 can be UUIDs.");
        }
        LongBuffer buf = ByteBuffer.wrap(mValue).asLongBuffer();
        return new UUID(buf.get(), buf.get());
    }

    /**
     * Gives you the byte array backing this Identifier. Note that Identifiers are immutable,
     * so changing the the returned array will not result in a changed Identifier.
     *
     * @return a deep copy of the data backing this Identifier.
     */
    public byte[] toByteArray() {
        return mValue.clone();
    }

    /**
     * Compares two identifiers.
     * When the Identifiers don't have the same length, the Identifier having the shortest
     * array is considered smaller than the other.
     *
     * @param  that the other identifier
     * @return      0 if both identifiers are equal.  Otherwise returns -1 or 1 depending
     *              on which is bigger than the other.
     * @see         Comparable#compareTo
     */
    @Override
    public int compareTo(Identifier that) {
        if (mValue.length != that.mValue.length) {
            return mValue.length < that.mValue.length ? -1 : 1;
        }
        for (int i = 0; i < mValue.length; i++) {
            if (mValue[i] != that.mValue[i]) {
                return mValue[i] < that.mValue[i] ? -1 : 1;
            }
        }
        return 0;
    }
}
