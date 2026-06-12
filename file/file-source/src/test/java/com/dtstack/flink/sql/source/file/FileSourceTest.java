/*
 * Licensed to the Apache Software Foundation (ASF) under one
 * or more contributor license agreements.  See the NOTICE file
 * distributed with this work for additional information
 * regarding copyright ownership.  The ASF licenses this file
 * to you under the Apache License, Version 2.0 (the
 * "License"); you may not use this file except in compliance
 * with the License.  You may obtain a copy of the License at
 *
 *     http://www.apache.org/licenses/LICENSE-2.0
 *
 * Unless required by applicable law or agreed to in writing, software
 * distributed under the License is distributed on an "AS IS" BASIS,
 * WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
 * See the License for the specific language governing permissions and
 * limitations under the License.
 */

package com.dtstack.flink.sql.source.file;

import org.junit.Assert;
import org.junit.Test;

import java.net.URI;

/**
 * @author tiezhu
 * @date 2021/3/10 星期三
 * Company dtstack
 */
public class FileSourceTest {

    // -------------------------------------------------------
    // buildFileUri: normal local paths
    // -------------------------------------------------------

    @Test
    public void testBuildFileUri_normalAbsolutePath() {
        URI uri = FileSource.buildFileUri("/home/user/data", "test.csv");
        Assert.assertNull(uri.getScheme());
        Assert.assertEquals("/home/user/data/test.csv", uri.getPath());
    }

    @Test
    public void testBuildFileUri_relativePath() {
        URI uri = FileSource.buildFileUri(".", "test.csv");
        Assert.assertNull(uri.getScheme());
        Assert.assertEquals("./test.csv", uri.getPath());
    }

    // -------------------------------------------------------
    // buildFileUri: trailing slash on filePath
    // -------------------------------------------------------

    @Test
    public void testBuildFileUri_trailingSlashOnPath() {
        URI uri = FileSource.buildFileUri("/home/user/data/", "test.csv");
        Assert.assertNull(uri.getScheme());
        Assert.assertEquals("/home/user/data/test.csv", uri.getPath());
    }

    @Test
    public void testBuildFileURI_multipleTrailingSlashes() {
        URI uri = FileSource.buildFileUri("/home/user/data///", "test.csv");
        Assert.assertNull(uri.getScheme());
        Assert.assertEquals("/home/user/data/test.csv", uri.getPath());
    }

    @Test
    public void testBuildFileURI_relativePathWithTrailingSlash() {
        URI uri = FileSource.buildFileUri("./", "test.csv");
        Assert.assertNull(uri.getScheme());
        Assert.assertEquals("./test.csv", uri.getPath());
    }

    // -------------------------------------------------------
    // buildFileUri: leading slash on fileName
    // -------------------------------------------------------

    @Test
    public void testBuildFileURI_leadingSlashOnFileName() {
        URI uri = FileSource.buildFileUri("/home/user/data", "/test.csv");
        Assert.assertEquals("/home/user/data/test.csv", uri.getPath());
    }

    @Test
    public void testBuildFileURI_trailingSlashAndLeadingSlash() {
        URI uri = FileSource.buildFileUri("/data/", "/test.csv");
        Assert.assertEquals("/data/test.csv", uri.getPath());
    }

    // -------------------------------------------------------
    // buildFileUri: file:// scheme
    // -------------------------------------------------------

    @Test
    public void testBuildFileURI_fileScheme() {
        URI uri = FileSource.buildFileUri("file:///home/user/data", "test.csv");
        Assert.assertEquals("file", uri.getScheme());
        Assert.assertEquals("/home/user/data/test.csv", uri.getPath());
    }

    @Test
    public void testBuildFileURI_fileSchemeWithTrailingSlash() {
        URI uri = FileSource.buildFileUri("file:///home/user/data/", "test.csv");
        Assert.assertEquals("file", uri.getScheme());
        Assert.assertEquals("/home/user/data/test.csv", uri.getPath());
    }

    // -------------------------------------------------------
    // buildFileUri: hdfs:// scheme
    // -------------------------------------------------------

    @Test
    public void testBuildFileURI_hdfsScheme() {
        URI uri = FileSource.buildFileUri("hdfs://namenode:8020/data", "test.csv");
        Assert.assertEquals("hdfs", uri.getScheme());
        Assert.assertEquals("namenode:8020", uri.getAuthority());
        Assert.assertEquals("/data/test.csv", uri.getPath());
    }

    @Test
    public void testBuildFileURI_hdfsSchemeWithTrailingSlash() {
        URI uri = FileSource.buildFileUri("hdfs://namenode:8020/data/", "test.csv");
        Assert.assertEquals("hdfs", uri.getScheme());
        Assert.assertEquals("namenode:8020", uri.getAuthority());
        Assert.assertEquals("/data/test.csv", uri.getPath());
    }

    // -------------------------------------------------------
    // buildFileUri: Windows-style backslash paths
    // -------------------------------------------------------

    @Test
    public void testBuildFileURI_windowsBackslashTrailingSeparator() {
        // Backslashes in trailing position are stripped; joined with forward slash
        URI uri = FileSource.buildFileUri("C:\\data\\", "test.csv");
        Assert.assertFalse("URI should not contain backslash",
            uri.toString().contains("\\"));
        Assert.assertTrue("URI should contain forward slash",
            uri.toString().contains("/"));
    }

    @Test
    public void testBuildFileURI_windowsBackslashLeadingOnFileName() {
        URI uri = FileSource.buildFileUri("C:\\data", "\\test.csv");
        Assert.assertFalse("URI should not contain backslash",
            uri.toString().contains("\\"));
    }
}
