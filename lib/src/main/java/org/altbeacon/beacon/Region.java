/**
 * Radius Networks, Inc.
 * http://www.radiusnetworks.com
 *
 * @author David G. Young
 *
 * Licensed to the Apache Software Foundation (ASF) under one
 * or more contributor license agreements.  See the NOTICE file
 * distributed with this work for additional information
 * regarding copyright ownership.  The ASF licenses this file
 * to you under the Apache License, Version 2.0 (the
 * "License"); you may not use this file except in compliance
 * with the License.  You may obtain a copy of the License at
 *
 *   http://www.apache.org/licenses/LICENSE-2.0
 *
 * Unless required by applicable law or agreed to in writing,
 * software distributed under the License is distributed on an
 * "AS IS" BASIS, WITHOUT WARRANTIES OR CONDITIONS OF ANY
 * KIND, either express or implied.  See the License for the
 * specific language governing permissions and limitations
 * under the License.
 */
package org.altbeacon.beacon;

import android.os.Parcel;
import android.os.Parcelable;

import java.io.Serializable;
import java.util.ArrayList;
import java.util.List;
import java.util.regex.Pattern;

/**
 * This class represents a criteria of fields used to match beacons.
 *
 * <h3>Identity: {@code uniqueId}</h3>
 *
 * <p>The {@code uniqueId} field is the <b>sole determinant of Region identity</b>.
 * {@link #equals(Object)} and {@link #hashCode()} are implemented entirely in terms of
 * {@code uniqueId}; identifiers, Bluetooth MAC address and {@link BeaconParser} are
 * <b>not</b> part of the equality check. This means:</p>
 *
 * <ul>
 *   <li>Two {@code Region} objects with the <b>same</b> {@code uniqueId} but different
 *       identifiers/MAC/parser are considered <b>equal</b>.</li>
 *   <li>Two {@code Region} objects with <b>different</b> {@code uniqueId} values are
 *       considered <b>different</b>, even if every other field is identical.</li>
 * </ul>
 *
 * <p>This design directly affects {@link BeaconManager} start/stop operations:
 * {@code BeaconManager} stores regions in a {@code Set} keyed by equality, so you
 * <b>must</b> pass the <b>same {@code uniqueId}</b> to stop ranging/monitoring as you
 * used to start it. The identifiers, MAC address and parser on the stop-region are
 * irrelevant for the lookup (though they are sent to the service via IPC).</p>
 *
 * <h3>Beacon matching: {@code matchesBeacon}</h3>
 *
 * <p>Once a region is registered for ranging or monitoring, every discovered beacon is
 * tested against it via {@link #matchesBeacon(Beacon)}. Three checks are applied in
 * order, <b>all</b> of which must pass for a match:</p>
 *
 * <ol>
 *   <li><b>BeaconParser type</b> — If the region was constructed with a
 *       {@link BeaconParser} whose {@code identifier} is non-null, the beacon must have
 *       been decoded by a parser with the same identifier. Beacons decoded by a
 *       different parser (or with no parser identifier) are rejected.</li>
 *   <li><b>Identifier wildcards</b> — Each identifier position in the region is
 *       compared to the beacon's corresponding identifier. A {@code null} identifier
 *       in the region is a <b>wildcard</b> that matches any value at that position.
 *       If the region has more identifier slots than the beacon, the missing beacon
 *       identifiers are treated as {@code null} (so a non-null region value at that
 *       position will <b>not</b> match).</li>
 *   <li><b>Bluetooth MAC address</b> — If the region was constructed with a
 *       non-null Bluetooth address, it must case-insensitively equal the beacon's
 *       hardware address.</li>
 * </ol>
 *
 * <h3>Common pitfall: "stop ranging did not work"</h3>
 *
 * <p>A frequent mistake is to construct a <b>new</b> {@code Region} with the same
 * identifiers but a <b>different</b> {@code uniqueId} and pass it to
 * {@code stopRangingBeaconsInRegion}. Because equality is based only on
 * {@code uniqueId}, the library cannot find the original region and the stop call
 * silently does nothing. Always reuse or reconstruct the region with the
 * <b>same {@code uniqueId}</b>.</p>
 *
 * <h3>Example: correct start / stop ranging</h3>
 *
 * <pre>{@code
 * // --- Define ONCE and keep a reference ---
 * BeaconParser eddystoneParser = new BeaconParser("eddystone")
 *         .setBeaconLayout(BeaconParser.EDDYSTONE_UID_LAYOUT);
 *
 * // uniqueId is the handle — remember it for stop.
 * String regionId = "my-eddystone-region";
 * Region region = new Region(regionId, eddystoneParser,
 *         Identifier.parse("0x1234567890abcdef"), null, null);
 *
 * // Start ranging
 * beaconManager.startRangingBeacons(region);
 *
 * // ... later ...
 *
 * // Stop ranging — SAME uniqueId is the key.
 * // Identifiers / parser / MAC on this object are irrelevant for the lookup,
 * // but it is safest to pass the exact same instance.
 * beaconManager.stopRangingBeacons(region);
 *
 * // Alternatively, a bare region with only the uniqueId also works:
 * Region stopHandle = new Region(regionId, (List<Identifier>) null);
 * beaconManager.stopRangingBeacons(stopHandle);
 * }</pre>
 *
 * @author dyoung
 * @see BeaconManager#startRangingBeacons(Region)
 * @see BeaconManager#stopRangingBeacons(Region)
 * @see BeaconParser
 */
public class Region implements Parcelable, Serializable {
    private static final String TAG = "Region";
    private static final Pattern MAC_PATTERN = Pattern.compile("^[0-9A-Fa-f]{2}\\:[0-9A-Fa-f]{2}\\:[0-9A-Fa-f]{2}\\:[0-9A-Fa-f]{2}\\:[0-9A-Fa-f]{2}\\:[0-9A-Fa-f]{2}$");
    /**
     * Required to make class Parcelable
     */
    public static final Parcelable.Creator<Region> CREATOR
            = new Parcelable.Creator<Region>() {
        public Region createFromParcel(Parcel in) {
            return new Region(in);
        }

        public Region[] newArray(int size) {
            return new Region[size];
        }
    };
    protected final List<Identifier> mIdentifiers;
    protected final String mBluetoothAddress;
    protected final String mUniqueId;
    protected final BeaconParser mBeaconParser;
    /**
     * Constructs a new Region object to be used for Ranging or Monitoring
     * @param uniqueId - A unique identifier used to later cancel Ranging and Monitoring, or change the region being Ranged/Monitored.
     *                 This is the <b>only</b> field used by {@link #equals(Object)} and {@link #hashCode()}.
     * @param id1 - most significant identifier (can be null to act as a wildcard)
     * @param id2 - second most significant identifier (can be null to act as a wildcard)
     * @param id3 - third most significant identifier (can be null to act as a wildcard)
     */
    public Region(String uniqueId, Identifier id1, Identifier id2, Identifier id3) {
        this.mIdentifiers = new ArrayList<Identifier>(3);
        this.mIdentifiers.add(id1);
        this.mIdentifiers.add(id2);
        this.mIdentifiers.add(id3);
        this.mUniqueId = uniqueId;
        this.mBluetoothAddress = null;
        this.mBeaconParser = null;
        if (uniqueId == null) {
            throw new NullPointerException("uniqueId may not be null");
        }
    }

    /**
     * Constructs a new Region object to be used for Ranging or Monitoring
     * @param uniqueId - A unique identifier used to later cancel Ranging and Monitoring, or change the region being Ranged/Monitored
     * @param identifiers - list of identifiers for this region
     */
    public Region(String uniqueId, List<Identifier> identifiers) {
       this(uniqueId, identifiers, null);
    }

    /**
     * Constructs a new Region object to be used for Ranging or Monitoring.
     *
     * <p>Both identifiers and a Bluetooth MAC address can be supplied. Both filters
     * are applied in {@link #matchesBeacon(Beacon)}: identifiers are checked first
     * (with {@code null} acting as a wildcard), and then the MAC address is checked
     * if non-null.</p>
     *
     * @param uniqueId - A unique identifier used to later cancel Ranging and Monitoring, or change the region being Ranged/Monitored.
     *                 This is the <b>only</b> field used by {@link #equals(Object)} and {@link #hashCode()}.
     * @param identifiers - list of identifiers for this region; a null element is a wildcard
     * @param bluetoothAddress - Bluetooth MAC address used as an additional filter (may be null)
     * @throws IllegalArgumentException if a non-null MAC address has an invalid format
     */
    public Region(String uniqueId, List<Identifier> identifiers, String bluetoothAddress) {
        validateMac(bluetoothAddress);
        this.mIdentifiers = new ArrayList<Identifier>(identifiers);
        this.mUniqueId = uniqueId;
        this.mBluetoothAddress = bluetoothAddress;
        this.mBeaconParser = null;
        if (uniqueId == null) {
            throw new NullPointerException("uniqueId may not be null");
        }
    }

    /**
     * Constructs a new Region object to be used for Ranging or Monitoring.
     *
     * <p>This is the most flexible constructor. It allows binding a {@link BeaconParser}
     * to the region so that only beacons decoded by a parser with the same
     * {@code identifier} will match (see {@link #matchesBeacon(Beacon)}). If the
     * supplied parser has a null {@code identifier}, the parser-type filter is
     * effectively disabled.</p>
     *
     * <p>When using {@link BeaconManager#startRangingBeacons(Region)}, if the region
     * carries a parser with a non-null identifier that is not yet registered, the
     * library will automatically add it to the global parser list.</p>
     *
     * @param uniqueId - A unique identifier used to later cancel Ranging and Monitoring, or change the region being Ranged/Monitored.
     *                 This is the <b>only</b> field used by {@link #equals(Object)} and {@link #hashCode()}.
     * @param beaconParser - The parser whose {@code identifier} restricts which decoded beacons can match this region (may be null)
     * @param identifiers - list of identifiers for this region; a null element is a wildcard (may be null for an empty list)
     * @param bluetoothAddress - Bluetooth MAC address used as an additional filter (may be null)
     * @param apiVersion - reserved for future use; pass {@code 3}
     */
    public Region(String uniqueId, BeaconParser beaconParser, List<Identifier> identifiers, String bluetoothAddress, int apiVersion) {
        validateMac(bluetoothAddress);
        if (identifiers == null) {
            this.mIdentifiers = new ArrayList<>();
        }
        else {
            this.mIdentifiers = new ArrayList<>(identifiers);
        }
        this.mUniqueId = uniqueId;
        this.mBluetoothAddress = bluetoothAddress;
        this.mBeaconParser = beaconParser;
        if (uniqueId == null) {
            throw new NullPointerException("uniqueId may not be null");
        }
    }
    public Region(String uniqueId, BeaconParser beaconParser, Identifier id1, Identifier id2, Identifier id3) {
        this(uniqueId, beaconParser, new ArrayList<Identifier>(3), null, 3);
        this.mIdentifiers.add(id1);
        this.mIdentifiers.add(id2);
        this.mIdentifiers.add(id3);
    }

    /**
     * Constructs a new Region object that matches beacons solely by Bluetooth MAC address.
     *
     * <p>The identifier list is empty, so identifier filtering is not applied (all
     * identifiers are effectively wildcards). This is useful when you want to range
     * or monitor a specific physical device regardless of its beacon identifiers.</p>
     *
     * @param uniqueId - A unique identifier used to later cancel Ranging and Monitoring, or change the region being Ranged/Monitored.
     *                 This is the <b>only</b> field used by {@link #equals(Object)} and {@link #hashCode()}.
     * @param bluetoothAddress - the Bluetooth MAC address to match (case-insensitive, format {@code "AA:BB:CC:DD:EE:FF"})
     * @throws IllegalArgumentException if the MAC address format is invalid
     */
    public Region(String uniqueId, String bluetoothAddress) {
        validateMac(bluetoothAddress);
        this.mBluetoothAddress = bluetoothAddress;
        this.mUniqueId = uniqueId;
        this.mIdentifiers = new ArrayList<Identifier>();
        this.mBeaconParser = null;
        if (uniqueId == null) {
            throw new NullPointerException("uniqueId may not be null");
        }
    }

    /**
     * Convenience method to get the first identifier
     * @return
     */
    public Identifier getId1() {
        return getIdentifier(0);
    }

    /**
     * Convenience method to get the second identifier
     * @return
     */
    public Identifier getId2() {
        return getIdentifier(1);
    }

    /**
     * Convenience method to get the third identifier
     * @return
     */
    public Identifier getId3() {
        return getIdentifier(2);
    }

    /**
     * Returns the 0-indexed identifier
     * Note:  IMPORTANT:  to get id1, you would call getIdentifier(0);
     * @param i
     * @return
     */
    public Identifier getIdentifier(int i) {
        return mIdentifiers.size() > i ? mIdentifiers.get(i) : null;
    }

    public List<Identifier> getIdentifiers() {
        return new ArrayList<>(mIdentifiers);
    }

    /**
     * Returns the unique identifier string of this region.
     *
     * <p>This value is the <b>sole key</b> used by {@link BeaconManager} to look up
     * and cancel ranging/monitoring sessions. It is also the only field used by
     * {@link #equals(Object)} and {@link #hashCode()}. Retain or record this value
     * when starting ranging so that you can pass it (inside a {@code Region} object)
     * to the corresponding stop call.</p>
     *
     * @return the unique identifier string (never null)
     */
    public String getUniqueId() {
        return mUniqueId;
    }

    /**
     * Returns the mac address used to filter for beacons
     */
    public String getBluetoothAddress() { return mBluetoothAddress; }

    /**
     * Checks to see if a {@link Beacon} object matches the criteria of this Region.
     *
     * <p>Three independent filters are applied in order; <b>all must pass</b> for the
     * method to return {@code true}:</p>
     *
     * <ol>
     *   <li><b>BeaconParser type</b> — If this region was constructed with a
     *       {@link BeaconParser} whose {@code identifier} is non-null,
     *       {@code beacon.getParserIdentifier()} must equal it. A region with no
     *       parser (or a parser with a null identifier) matches beacons from any
     *       parser.</li>
     *   <li><b>Identifiers</b> — Each identifier in this region is compared to the
     *       beacon's identifier at the same position. A {@code null} region
     *       identifier is a <b>wildcard</b> that matches any beacon value (including
     *       {@code null}). If the region has more identifier slots than the beacon
     *       has identifiers, the missing beacon identifiers are treated as
     *       {@code null}; a non-null region identifier at such a position will cause
     *       the match to fail.</li>
     *   <li><b>Bluetooth MAC address</b> — If this region has a non-null
     *       {@link #mBluetoothAddress}, it must case-insensitively equal the
     *       beacon's hardware address.</li>
     * </ol>
     *
     * <p>Note that this method is independent of {@link #equals(Object)}: equality
     * is based only on {@code uniqueId}, while matching inspects identifiers, parser
     * type and MAC address.</p>
     *
     * @param beacon the beacon to check to see if it is in the Region
     * @return true if the beacon satisfies all of this region's filter criteria
     */
    public boolean matchesBeacon(Beacon beacon) {
        // If the region has a beacon parser type, it must match the beacon
        if (mBeaconParser != null && mBeaconParser.mIdentifier != null) {
            if (!mBeaconParser.mIdentifier.equals(beacon.getParserIdentifier())) {
                return false;
            }
        }
        // All identifiers must match, or the corresponding region identifier must be null.
        for (int i = mIdentifiers.size(); --i >= 0; ) {
            final Identifier identifier = mIdentifiers.get(i);
            Identifier beaconIdentifier = null;
            if (i < beacon.mIdentifiers.size()) {
                beaconIdentifier = beacon.getIdentifier(i);
            }
            if ((beaconIdentifier == null && identifier != null) ||
                    (beaconIdentifier != null  && identifier != null && !identifier.equals(beaconIdentifier))) {
                return false;
            }
        }
        if (mBluetoothAddress != null && !mBluetoothAddress.equalsIgnoreCase(beacon.mBluetoothAddress)) {
            return false;
        }
        return true;
    }

    /**
     * Returns a hash code based solely on {@link #mUniqueId}.
     *
     * <p>Identifiers, Bluetooth MAC address and {@link BeaconParser} are <b>not</b>
     * part of the hash. Two regions with the same {@code uniqueId} will always
     * produce the same hash code regardless of their other fields.</p>
     */
    @Override
    public int hashCode() {
        return this.mUniqueId.hashCode();
    }

    /**
     * Two {@code Region} objects are equal if and only if their {@code uniqueId}
     * strings are equal.
     *
     * <p>Identifiers, Bluetooth MAC address and {@link BeaconParser} are <b>not</b>
     * compared. This is by design: {@code uniqueId} is the handle used to start and
     * stop ranging/monitoring in {@link BeaconManager}, which stores regions in
     * equality-based collections ({@code Set}, {@code Map}).</p>
     *
     * <p><b>Implication:</b> passing a newly-constructed {@code Region} with different
     * identifiers but the <b>same</b> {@code uniqueId} to
     * {@code BeaconManager.stopRangingBeaconsInRegion} <b>will</b> stop the original
     * region. Conversely, passing a {@code Region} with different identifiers and a
     * <b>different</b> {@code uniqueId} will <b>not</b> stop anything, even if the
     * identifiers happen to be identical to those of a ranged region.</p>
     */
    @Override
    public boolean equals(Object other) {
        if (other instanceof Region) {
            return ((Region)other).mUniqueId.equals(this.mUniqueId);
        }
        return false;
    }

    /**
     * Compares the identifier lists of two regions for logical equality, independent
     * of their {@code uniqueId} values. Two regions have the same identifiers if
     * their identifier lists are the same size and each corresponding identifier is
     * equal (treating two {@code null}s as equal).
     *
     * <p>This is used internally by
     * {@code MonitoringStatus} to detect whether a re-registered region has changed
     * its filter criteria, which may trigger a state reset.</p>
     */
    public boolean hasSameIdentifiers(Region region) {
        if (region.mIdentifiers.size() == this.mIdentifiers.size()) {
            for (int i = 0 ; i < region.mIdentifiers.size(); i++) {

                if (region.getIdentifier(i) == null && this.getIdentifier(i) != null) {
                    return false;
                }
                else if (region.getIdentifier(i) != null && this.getIdentifier(i) == null) {
                    return false;
                }
                else if (!(region.getIdentifier(i) == null && this.getIdentifier(i) == null)) {
                    if (!region.getIdentifier(i).equals(this.getIdentifier(i))) {
                        return false;
                    }
                }
            }
        }
        else {
            return false;
        }
        return true;
    }



    public String toString() {
        StringBuilder sb = new StringBuilder();
        int i = 1;
        for (Identifier identifier: mIdentifiers) {
            if (i > 1) {
                sb.append(" ");
            }
            sb.append("id");
            sb.append(i);
            sb.append(": ");
            sb.append(identifier == null ? "null" : identifier.toString());
            i++;
        }
        return sb.toString();
    }

    public int describeContents() {
        return 0;
    }

    public void writeToParcel(Parcel out, int flags) {
        out.writeString(mUniqueId);
        out.writeString(mBluetoothAddress);
        out.writeInt(mIdentifiers.size());

        for (Identifier identifier: mIdentifiers) {
            if (identifier != null) {
                out.writeString(identifier.toString());
            }
            else {
                out.writeString(null);
            }
        }
        if (mBeaconParser != null) {
            out.writeString(mBeaconParser.toString());
        }
        else {
            out.writeString(null);
        }
    }

    protected Region(Parcel in) {
        mUniqueId = in.readString();
        mBluetoothAddress = in.readString();
        int size = in.readInt();
        mIdentifiers = new ArrayList<Identifier>(size);
        for (int i = 0; i < size; i++) {
            String identifierString = in.readString();
            if (identifierString == null) {
                mIdentifiers.add(null);
            } else {
                Identifier identifier = Identifier.parse(identifierString);
                mIdentifiers.add(identifier);
            }
        }
        String beaconParserString = in.readString();
        if (beaconParserString != null) {
            this.mBeaconParser = BeaconParser.fromString(beaconParserString);
        }
        else {
            this.mBeaconParser = null;
        }
    }

    private void validateMac(String mac) throws IllegalArgumentException {
        if (mac != null) {
            if(!MAC_PATTERN.matcher(mac).matches()) {
                throw new IllegalArgumentException("Invalid mac address: '"+mac+"' Must be 6 hex bytes separated by colons.");
            }
        }
    }

    /**
     * Returns a clone of this instance.
     * @deprecated instances of this class are immutable and therefore don't have to be cloned when
     * used in concurrent code.
     * @return a new instance of this class with the same uniqueId and identifiers
     */
    @Override
    @Deprecated
    public Region clone() {
        return new Region(mUniqueId, mIdentifiers, mBluetoothAddress);
    }

}
