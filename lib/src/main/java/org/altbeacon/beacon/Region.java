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
 * <h3>Two distinct matching concepts</h3>
 *
 * A Region participates in two separate kinds of matching that use <em>different</em> fields:
 *
 * <ol>
 *   <li><b>Region identity ({@link #equals}/{@link #hashCode}) &mdash; based solely on
 *       {@code uniqueId}.</b>
 *       The {@code uniqueId} is the key used by {@link BeaconManager} to pair a
 *       {@code startRanging}/{@code startMonitoring} call with the corresponding
 *       {@code stopRanging}/{@code stopMonitoring} call.  All internal collections
 *       ({@code Set<Region>}, {@code Map<Region, …>}) use this identity.
 *       Two Region objects with the same {@code uniqueId} are considered <em>equal</em>
 *       regardless of their identifiers, Bluetooth address, or beacon parser.
 *       <p><b>Common pitfall:</b> if you create a new Region with a <em>different</em>
 *       {@code uniqueId} and pass it to a stop method, the previously started region will
 *       <em>not</em> be cancelled because the two Region objects are not equal.
 *       Always reuse the same {@code uniqueId} string for start and stop.</p></li>
 *
 *   <li><b>Beacon filtering ({@link #matchesBeacon}) &mdash; based on identifiers,
 *       Bluetooth MAC address, and {@link BeaconParser}.</b>
 *       At scan time, each detected beacon is checked against registered regions via
 *       {@code matchesBeacon}.  This method never looks at {@code uniqueId}; it examines
 *       only the following fields, all of which must pass for a match:
 *       <ul>
 *         <li><b>Identifiers</b> &ndash; compared positionally.  A {@code null} entry in
 *             the region's identifier list acts as a <em>wildcard</em> and matches any value
 *             (including {@code null}) at that position.  If the region's identifier list is
 *             shorter than the beacon's, the extra beacon identifiers are ignored.</li>
 *         <li><b>Bluetooth MAC address</b> &ndash; if set on the region (non-{@code null}),
 *             the beacon's address must match (case-insensitive).  The MAC format must be
 *             six colon-separated hex bytes, e.g. {@code "01:02:03:04:05:06"}.
 *             If the region's MAC is {@code null}, any beacon address is accepted.
 *             MAC filtering is independent of identifier filtering; both constraints are
 *             applied together (logical AND).</li>
 *         <li><b>BeaconParser</b> &ndash; if set on the region and the parser has a non-null
 *             {@linkplain BeaconParser#getIdentifier() identifier}, the beacon's
 *             {@linkplain Beacon#getParserIdentifier() parser identifier} must match it.
 *             This restricts the region to beacons decoded by a specific parser, which is
 *             useful when multiple beacon formats are active simultaneously.
 *             When using the {@link BeaconManager#startRangingBeacons(Region)} or
 *             {@link BeaconManager#startMonitoring(Region)} auto-bind methods, the parser
 *             attached to the region is automatically added to the manager's parser list.</li>
 *       </ul></li>
 * </ol>
 *
 * <h3>Usage example (Java)</h3>
 * <pre>{@code
 * // The uniqueId "my-region" ties start and stop together.
 * // id1 is fixed; id2 and id3 are null wildcards.
 * Region region = new Region("my-region",
 *         Identifier.parse("2F234454-CF6D-4A0F-ADF2-F4911BA9FFA6"), null, null);
 *
 * BeaconManager mgr = BeaconManager.getInstanceForApplication(context);
 * mgr.addRangeNotifier((beacons, reg) -> {
 *     for (Beacon b : beacons) {
 *         Log.d(TAG, "Beacon " + b + " is " + b.getDistance() + "m away");
 *     }
 * });
 *
 * // Start ranging
 * mgr.startRangingBeacons(region);
 *
 * // Later, stop ranging — must use the same uniqueId ("my-region").
 * // Identifiers, MAC, and parser are irrelevant for the stop lookup.
 * mgr.stopRangingBeacons(region);
 *
 * // --- Filtering by Bluetooth MAC ---
 * Region macRegion = new Region("mac-region", "01:02:03:04:05:06");
 * mgr.startRangingBeacons(macRegion);
 *
 * // --- Filtering by custom BeaconParser ---
 * BeaconParser eddystone = new BeaconParser("eddystone-uid")
 *         .setBeaconLayout("s:0-1=feaa,m:2-2=00,p:3-3:-41,i:4-13,i:14-19");
 * Region eddyRegion = new Region("eddy-region", eddystone,
 *         Identifier.parse("0x00010203040506070809"), null, null);
 * mgr.startRangingBeacons(eddyRegion);
 * }</pre>
 *
 * @author dyoung
 *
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
     * @param uniqueId - A unique identifier used to later cancel Ranging and Monitoring, or change the region being Ranged/Monitored
     * @param id1 - most significant identifier (can be null)
     * @param id2 - second most significant identifier (can be null)
     * @param id3 - third most significant identifier (can be null)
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
     * Constructs a new Region object to be used for Ranging or Monitoring
     * @param uniqueId - A unique identifier used to later cancel Ranging and Monitoring, or change the region being Ranged/Monitored
     * @param identifiers - list of identifiers for this region
     * @param bluetoothAddress - mac address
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
     * Constructs a new Region object to be used for Ranging or Monitoring
     * @param uniqueId - A unique identifier used to later cancel Ranging and Monitoring, or change the region being Ranged/Monitored
     * @param beaconParser - The parser used to decode the beacon identifiers
     * @param identifiers - list of identifiers for this region
     * @param bluetoothAddress - mac address
     * @param apiVersion - future use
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
     * Constructs a new Region object to be used for Ranging or Monitoring
     * @param uniqueId - A unique identifier used to later cancel Ranging and Monitoring, or change the region being Ranged/Monitored
     * @param bluetoothAddress - mac address used to match beacons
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
     * Returns the identifier used to start or stop ranging/monitoring this region when calling
     * the <code>BeaconManager</code> methods.
     * @return
     */
    public String getUniqueId() {
        return mUniqueId;
    }

    /**
     * Returns the mac address used to filter for beacons
     */
    public String getBluetoothAddress() { return mBluetoothAddress; }

    /**
     * Checks whether a detected {@link Beacon} satisfies this region's filtering criteria.
     *
     * <p>The match is determined by three independent checks, all of which must pass:
     * <ol>
     *   <li><b>BeaconParser filter</b> &ndash; if this region has a {@link BeaconParser} with a
     *       non-null {@linkplain BeaconParser#getIdentifier() identifier}, the beacon's
     *       {@linkplain Beacon#getParserIdentifier() parser identifier} must be equal to it.
     *       If no parser is set, this check is skipped.</li>
     *   <li><b>Identifier filter</b> &ndash; each non-null identifier in this region must
     *       {@link Identifier#equals equal} the beacon's identifier at the same position.
     *       A {@code null} entry acts as a wildcard and matches any value.  If this region's
     *       identifier list is shorter than the beacon's, unmatched beacon identifiers are
     *       ignored.</li>
     *   <li><b>Bluetooth MAC filter</b> &ndash; if this region has a non-null
     *       {@link #getBluetoothAddress()}, the beacon's Bluetooth address must match
     *       (case-insensitive).  If the region's address is {@code null}, any MAC is accepted.</li>
     * </ol>
     *
     * <p>Note: this method does <em>not</em> consider {@link #getUniqueId()}.  The {@code uniqueId}
     * is used only for region identity (see {@link #equals}).
     *
     * @param beacon the beacon to check to see if it is in the Region
     * @return {@code true} if the beacon matches all of this region's filtering criteria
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
     * Returns a hash code based solely on {@link #getUniqueId()}.
     *
     * <p>Identifiers, Bluetooth MAC address, and {@link BeaconParser} are <em>not</em> included
     * in the hash.  This is intentional: {@link BeaconManager} stores regions in
     * {@link java.util.Set} and {@link java.util.Map} collections keyed by {@code uniqueId},
     * so that a stop call with the same {@code uniqueId} will find and remove the previously
     * started region regardless of its other fields.
     *
     * @return hash code derived from {@code uniqueId}
     */
    @Override
    public int hashCode() {
        return this.mUniqueId.hashCode();
    }

    /**
     * Two {@code Region} objects are equal if and only if they have the same
     * {@link #getUniqueId()}.
     *
     * <p><b>Important:</b> identifiers, Bluetooth MAC address, and {@link BeaconParser} are
     * <em>not</em> compared.  This means a Region created with different identifiers but the
     * same {@code uniqueId} is considered equal to the original, which is exactly how
     * {@link BeaconManager#stopRangingBeacons(Region)} and
     * {@link BeaconManager#stopMonitoring(Region)} locate the region to cancel.
     *
     * <p>To compare the actual filtering criteria of two regions, use
     * {@link #hasSameIdentifiers(Region)} instead.
     *
     * @param other the object to compare
     * @return {@code true} if {@code other} is a {@code Region} with the same {@code uniqueId}
     */
    @Override
    public boolean equals(Object other) {
        if (other instanceof Region) {
            return ((Region)other).mUniqueId.equals(this.mUniqueId);
        }
        return false;
    }

    /**
     * Compares the identifier lists of two regions element by element.
     *
     * <p>Unlike {@link #equals(Object)}, this method ignores {@code uniqueId} and examines only
     * the identifiers.  Two regions have the "same identifiers" when their lists are the same
     * length and every corresponding pair is either both {@code null} or
     * {@link Identifier#equals equal}.
     *
     * <p>Bluetooth MAC address and {@link BeaconParser} are <em>not</em> compared by this method.
     *
     * @param region the region to compare identifiers with
     * @return {@code true} if both regions have identical identifier lists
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
