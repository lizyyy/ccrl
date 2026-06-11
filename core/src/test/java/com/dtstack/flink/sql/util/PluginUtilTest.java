package com.dtstack.flink.sql.util;

import com.google.common.collect.Maps;
import org.junit.Assert;
import org.junit.Rule;
import org.junit.Test;
import org.junit.rules.TemporaryFolder;

import java.io.File;
import java.io.IOException;
import java.net.MalformedURLException;
import java.net.URL;
import java.util.Map;

public class PluginUtilTest {

    @Rule
    public TemporaryFolder tempFolder = new TemporaryFolder();

    // ===================== getCoreJarFileName tests =====================

    @Test
    public void testGetCoreJarFileName_singleMatch() throws Exception {
        File dir = tempFolder.newFolder("plugin");
        new File(dir, "mysql-source-1.0.jar").createNewFile();
        new File(dir, "unrelated-other-1.0.jar").createNewFile();

        String result = PluginUtil.getCoreJarFileName(dir.getAbsolutePath(), "mysql-source", "shipfile");
        Assert.assertEquals("mysql-source-1.0.jar", result);
    }

    @Test
    public void testGetCoreJarFileName_multipleCandidates_stableOrder() throws Exception {
        File dir = tempFolder.newFolder("plugin-multi");
        // Create jars whose filesystem order could vary
        new File(dir, "mysql-source-1.2.jar").createNewFile();
        new File(dir, "mysql-source-1.0.jar").createNewFile();
        new File(dir, "mysql-source-1.1.jar").createNewFile();

        String result = PluginUtil.getCoreJarFileName(dir.getAbsolutePath(), "mysql-source", "shipfile");
        // Must always pick the lexicographically first candidate
        Assert.assertEquals("mysql-source-1.0.jar", result);

        // Run again to verify determinism
        String result2 = PluginUtil.getCoreJarFileName(dir.getAbsolutePath(), "mysql-source", "shipfile");
        Assert.assertEquals(result, result2);
    }

    @Test(expected = Exception.class)
    public void testGetCoreJarFileName_noMatch_throwsException() throws Exception {
        File dir = tempFolder.newFolder("plugin-empty");
        new File(dir, "unrelated-1.0.jar").createNewFile();

        PluginUtil.getCoreJarFileName(dir.getAbsolutePath(), "mysql-source", "shipfile");
    }

    @Test
    public void testGetCoreJarFileName_noMatch_exceptionContainsPrefix() throws Exception {
        File dir = tempFolder.newFolder("plugin-msg");
        try {
            PluginUtil.getCoreJarFileName(dir.getAbsolutePath(), "kafka-sink", "classpath");
            Assert.fail("Expected exception");
        } catch (Exception e) {
            Assert.assertTrue("Exception should contain path", e.getMessage().contains(dir.getAbsolutePath()));
            Assert.assertTrue("Exception should contain prefix", e.getMessage().contains("kafka-sink"));
        }
    }

    @Test
    public void testGetCoreJarFileName_noMatch_localTestReturnsNull() throws Exception {
        File dir = tempFolder.newFolder("plugin-localtest");

        String result = PluginUtil.getCoreJarFileName(dir.getAbsolutePath(), "mysql-source", "localtest");
        Assert.assertNull(result);
    }

    @Test(expected = Exception.class)
    public void testGetCoreJarFileName_dirNotExist_throwsException() throws Exception {
        String fakePath = tempFolder.getRoot().getAbsolutePath() + File.separator + "nonexistent";
        PluginUtil.getCoreJarFileName(fakePath, "mysql-source", "shipfile");
    }

    @Test
    public void testGetCoreJarFileName_dirNotExist_localTestReturnsNull() throws Exception {
        String fakePath = tempFolder.getRoot().getAbsolutePath() + File.separator + "nonexistent";
        String result = PluginUtil.getCoreJarFileName(fakePath, "mysql-source", "localtest");
        Assert.assertNull(result);
    }

    @Test
    public void testGetCoreJarFileName_prefixCaseInsensitive() throws Exception {
        File dir = tempFolder.newFolder("plugin-case");
        new File(dir, "MySQL-Source-1.0.jar").createNewFile();

        String result = PluginUtil.getCoreJarFileName(dir.getAbsolutePath(), "mysql-source", "shipfile");
        Assert.assertEquals("MySQL-Source-1.0.jar", result);
    }

    // ===================== source/sink path tests =====================

    @Test
    public void testBuildFinalJarFilePath_source() throws Exception {
        // Create directory structure: <root>/mysqlsource/mysql-source-1.0.jar
        File root = tempFolder.newFolder("sqlplugin");
        File sourceDir = new File(root, "mysqlsource");
        sourceDir.mkdirs();
        new File(sourceDir, "mysql-source-1.0.jar").createNewFile();

        URL url = PluginUtil.buildFinalJarFilePath("mysql", "Source", null, root.getAbsolutePath(), "shipfile");
        Assert.assertTrue(url.toString().endsWith("mysqlsource/mysql-source-1.0.jar"));
    }

    @Test
    public void testBuildFinalJarFilePath_sink() throws Exception {
        File root = tempFolder.newFolder("sqlplugin-sink");
        File sinkDir = new File(root, "kafkasink");
        sinkDir.mkdirs();
        new File(sinkDir, "kafka-sink-1.0.jar").createNewFile();

        URL url = PluginUtil.buildFinalJarFilePath("kafka", "Sink", null, root.getAbsolutePath(), "shipfile");
        Assert.assertTrue(url.toString().endsWith("kafkasink/kafka-sink-1.0.jar"));
    }

    @Test
    public void testBuildFinalJarFilePath_multipleJars_stableChoice() throws Exception {
        File root = tempFolder.newFolder("sqlplugin-multi");
        File sourceDir = new File(root, "mysqlsource");
        sourceDir.mkdirs();
        new File(sourceDir, "mysql-source-1.2.jar").createNewFile();
        new File(sourceDir, "mysql-source-1.0.jar").createNewFile();

        URL url = PluginUtil.buildFinalJarFilePath("mysql", "Source", null, root.getAbsolutePath(), "shipfile");
        Assert.assertTrue("Should pick lexicographically first jar",
                url.toString().endsWith("mysql-source-1.0.jar"));
    }

    // ===================== side path tests =====================

    @Test
    public void testBuildFinalSideJarFilePath_allSide() throws Exception {
        // Directory: <root>/mysqlallside/mysql-all-side-1.0.jar
        File root = tempFolder.newFolder("sqlplugin-side");
        File sideDir = new File(root, "mysqlallside");
        sideDir.mkdirs();
        new File(sideDir, "mysql-all-side-1.0.jar").createNewFile();

        URL url = PluginUtil.buildFinalSideJarFilePath("mysql", "all", "Side", null, root.getAbsolutePath(), "shipfile");
        Assert.assertTrue(url.toString().endsWith("mysqlallside/mysql-all-side-1.0.jar"));
    }

    @Test
    public void testBuildFinalSideJarFilePath_asyncSide() throws Exception {
        File root = tempFolder.newFolder("sqlplugin-async");
        File sideDir = new File(root, "mysqlasyncside");
        sideDir.mkdirs();
        new File(sideDir, "mysql-async-side-1.0.jar").createNewFile();

        URL url = PluginUtil.buildFinalSideJarFilePath("mysql", "async", "Side", null, root.getAbsolutePath(), "shipfile");
        Assert.assertTrue(url.toString().endsWith("mysqlasyncside/mysql-async-side-1.0.jar"));
    }

    @Test
    public void testBuildFinalSideJarFilePath_multipleJars_stableChoice() throws Exception {
        File root = tempFolder.newFolder("sqlplugin-side-multi");
        File sideDir = new File(root, "mysqlallside");
        sideDir.mkdirs();
        new File(sideDir, "mysql-all-side-2.0.jar").createNewFile();
        new File(sideDir, "mysql-all-side-1.0.jar").createNewFile();

        URL url = PluginUtil.buildFinalSideJarFilePath("mysql", "all", "Side", null, root.getAbsolutePath(), "shipfile");
        Assert.assertTrue("Should pick lexicographically first jar",
                url.toString().endsWith("mysql-all-side-1.0.jar"));
    }

    // ===================== dirtyData path tests =====================

    @Test
    public void testBuildDirtyPluginUrl_console() throws Exception {
        // Directory: <root>/dirtyData/console/dirtyconsumer-console-1.0.jar
        File root = tempFolder.newFolder("sqlplugin-dirty");
        File dirtyDir = new File(root, "dirtyData" + File.separator + "console");
        dirtyDir.mkdirs();
        new File(dirtyDir, "dirtyconsumer-console-1.0.jar").createNewFile();

        URL url = PluginUtil.buildDirtyPluginUrl("console", root.getAbsolutePath(), null, "shipfile");
        Assert.assertTrue(url.toString().contains("dirtyData"));
        Assert.assertTrue(url.toString().endsWith("dirtyconsumer-console-1.0.jar"));
    }

    @Test
    public void testBuildDirtyPluginUrl_multipleJars_stableChoice() throws Exception {
        File root = tempFolder.newFolder("sqlplugin-dirty-multi");
        File dirtyDir = new File(root, "dirtyData" + File.separator + "console");
        dirtyDir.mkdirs();
        new File(dirtyDir, "dirtyconsumer-console-2.0.jar").createNewFile();
        new File(dirtyDir, "dirtyconsumer-console-1.0.jar").createNewFile();

        URL url = PluginUtil.buildDirtyPluginUrl("console", root.getAbsolutePath(), null, "shipfile");
        Assert.assertTrue("Should pick lexicographically first jar",
                url.toString().endsWith("dirtyconsumer-console-1.0.jar"));
    }

    // ===================== existing tests =====================

    @Test(expected = Exception.class)
    public void buildSourceAndSinkPathByLoadMode() throws Exception {
        String type = "source";
        String prefix = "";
        String localSqlPluginPath = ".";
        String remoteSqlPluginPath = ".";
        try {
            PluginUtil.buildSourceAndSinkPathByLoadMode(type, prefix, localSqlPluginPath, remoteSqlPluginPath, "classpath");
        } catch (Exception e){
            PluginUtil.buildSourceAndSinkPathByLoadMode(type, prefix, localSqlPluginPath, remoteSqlPluginPath, "shipfile");
        }
    }

    @Test(expected = Exception.class)
    public void buildSidePathByLoadMode() throws Exception {
        PluginUtil.buildSidePathByLoadMode("", "", "", "", "", "");
        String type = "source";
        String prefix = "";
        String localSqlPluginPath = ".";
        String remoteSqlPluginPath = ".";
        try {
            PluginUtil.buildSidePathByLoadMode(type, "s", prefix, localSqlPluginPath, remoteSqlPluginPath, "classpath");
        } catch (Exception e){
            PluginUtil.buildSidePathByLoadMode(type, "a", prefix, localSqlPluginPath, remoteSqlPluginPath, "shipfile");
        }
    }


    @Test(expected = RuntimeException.class)
    public void getJarFileDirPath() {
        PluginUtil.getJarFileDirPath("a", "b", "");
    }

    @Test(expected = Exception.class)
    public void getSideJarFileDirPath() throws MalformedURLException {
        PluginUtil.getSideJarFileDirPath("a", "b", "c", "d", "");
    }

    @Test
    public void getGenerClassName() throws IOException {
        PluginUtil.getGenerClassName("a", "b");
    }

    @Test
    public void getSqlParserClassName(){
        PluginUtil.getSqlParserClassName("a", "b");
    }
    @Test
    public void getSqlSideClassName(){
        PluginUtil.getSqlSideClassName("a", "b", "c");
    }

    @Test
    public void objectToMap() throws Exception{
        Map<String, Object> cache = Maps.newHashMap();
        cache.put("k","v");
        PluginUtil.objectToMap(cache);
    }

    @Test
    public void jsonStrToObject() throws IOException {
        Assert.assertEquals(PluginUtil.jsonStrToObject("true", Boolean.class), true);
    }

    @Test
    public void stringToProperties() throws IOException{
        PluginUtil.stringToProperties("{}");
    }

}
