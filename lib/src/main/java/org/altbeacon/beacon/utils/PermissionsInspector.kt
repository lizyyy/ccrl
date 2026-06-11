package org.altbeacon.beacon.utils

import android.content.Context
import android.content.pm.PackageInfo
import android.content.pm.PackageManager
import android.os.Build
import org.altbeacon.beacon.logging.LogManager


/**
 * Inspects the app's merged `AndroidManifest.xml` at runtime to verify that all permissions
 * required for BLE beacon scanning are declared correctly.
 *
 * This class performs **manifest-level** checks (i.e., whether a permission is declared in the
 * manifest), not runtime grant checks. It is called automatically by [BeaconManager] when
 * scanning starts and will log errors for any missing or misconfigured permissions.
 *
 * ### Key checks
 * - `BLUETOOTH` and `BLUETOOTH_ADMIN` must be declared.
 * - At least one of `ACCESS_FINE_LOCATION` or `ACCESS_COARSE_LOCATION` must be declared.
 * - If `BLUETOOTH_SCAN` is declared with the `neverForLocation` flag, an error is logged
 *   because the OS will suppress BLE scan results that contain location-relevant data,
 *   effectively blocking beacon detection. This flag is commonly injected into the merged
 *   manifest by third-party libraries via the Android manifest merger — use Android Studio's
 *   *Merged Manifest* view to identify the source, then override it with
 *   `tools:remove="android:usesPermissionFlags"` in your app's manifest.
 * - `ACCESS_BACKGROUND_LOCATION` is recommended for background scanning on API 29+; a
 *   warning is logged if it is missing.
 *
 * @see BeaconManager
 */
class PermissionsInspector(private val context: Context) {
    /**
     * Returns `true` if the app's merged manifest contains a valid set of permissions for
     * BLE beacon scanning. Logs an error for each problem found.
     *
     * In debug builds, [BeaconManager] will throw a `RuntimeException` if this method
     * returns `false`, causing an immediate crash so the issue is caught during development.
     */
    fun hasDeclaredBluetoothScanPermissions(): Boolean {
        var ok = true
        if (!hasPermission(android.Manifest.permission.BLUETOOTH)) {
            LogManager.e(
                TAG,
                "BLUETOOTH permission not declared in AndroidManifest.xml.  Will not be able to scan for bluetooth beacons"
            )
            ok = false
        }
        if (!hasPermission(android.Manifest.permission.BLUETOOTH_ADMIN)) {
            LogManager.e(
                TAG,
                "BLUETOOTH_ADMIN permission not declared in AndroidManifest.xml.  Will not be able to scan for bluetooth beacons"
            )
            ok = false
        }
        if (!hasPermission(android.Manifest.permission.ACCESS_FINE_LOCATION) && !hasPermission(android.Manifest.permission.ACCESS_COARSE_LOCATION)) {
            LogManager.e(
                TAG,
                "Neither ACCESS_FINE_LOCATION nor ACCESS_COARSE_LOCATION permission declared in AndroidManifest.xml.  Will not be able to scan for bluetooth beacons"
            )
            ok = false
        }
        if (hasPermission(android.Manifest.permission.BLUETOOTH_SCAN, PackageInfo.REQUESTED_PERMISSION_NEVER_FOR_LOCATION)) {
            LogManager.e(
                TAG,
                "The neverForLocation permission flag is attached to BLUETOOTH_SCAN permission AndroidManifest.xml.  This will block detection of bluetooth beacons.  Please remove this from your AndroidManifest.xml, and if you don't see it, check the merged manifest in Android Studio, because it may have been added by another library you are using."
            )
            ok = false
        }

        if (!hasPermission(android.Manifest.permission.ACCESS_BACKGROUND_LOCATION)) {
            LogManager.w(
                TAG,
                "ACCESS_BACKGROUND_LOCATION permission not declared in AndroidManifest.xml.  Will not be able to scan for bluetooth beacons"
            )
        }

        return ok
    }
    fun hasPermission(permission: String, permissionFlag: Int? = null): Boolean {
        try {
            val info: PackageInfo = context.getPackageManager().getPackageInfo(
                context.packageName,
                PackageManager.GET_PERMISSIONS
            )
            if (info.requestedPermissions != null) {
                for (p in info.requestedPermissions) {
                    if (p == permission) {
                        if (permissionFlag != null && Build.VERSION.SDK_INT >= Build.VERSION_CODES.JELLY_BEAN) {
                            for (flag in info.requestedPermissionsFlags) {
                                if ((flag and permissionFlag) != 0) {
                                    return true // permission flag found
                                }
                            }
                            return false // permission flag not found
                        }
                        return true
                    }
                }
            }
        } catch (e: RuntimeException) {
            LogManager.e(TAG, "Can't read permissions")
        }
        return false
    }
    companion object {
        private val TAG = PermissionsInspector::class.java.simpleName
    }

}