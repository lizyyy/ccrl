package com.dtstack.flink.sql.watermarker;

import com.dtstack.flink.sql.table.AbstractSourceTableInfo;
import org.apache.flink.api.common.typeinfo.TypeInformation;
import org.apache.flink.api.java.typeutils.RowTypeInfo;
import org.apache.flink.streaming.api.datastream.DataStream;
import org.apache.flink.types.Row;
import org.junit.Assert;
import org.junit.Test;

import static org.mockito.Mockito.mock;
import static org.mockito.Mockito.when;

public class WaterMarkerAssignerTest {

    @Test
    public void checkNeedAssignWaterMarker(){
        WaterMarkerAssigner waterMarkerAssigner = new WaterMarkerAssigner();
        AbstractSourceTableInfo sourceTableInfo = mock(AbstractSourceTableInfo.class);
        when(sourceTableInfo.getEventTimeField()).thenReturn("ss");
        Assert.assertEquals(waterMarkerAssigner.checkNeedAssignWaterMarker(sourceTableInfo), true);

        when(sourceTableInfo.getEventTimeField()).thenReturn("");
        Assert.assertEquals(waterMarkerAssigner.checkNeedAssignWaterMarker(sourceTableInfo), false);
    }

    @Test
    public void assignWaterMarker(){
        WaterMarkerAssigner waterMarkerAssigner = new WaterMarkerAssigner();
        AbstractSourceTableInfo sourceTableInfo = mock(AbstractSourceTableInfo.class);
        DataStream<Row> dataStream = mock(DataStream.class);
        RowTypeInfo typeInfo = mock(RowTypeInfo.class);

        when(sourceTableInfo.getEventTimeField()).thenReturn("aa");
        when(sourceTableInfo.getMaxOutOrderness()).thenReturn(1);
        when(sourceTableInfo.getName()).thenReturn("roc");
        when(sourceTableInfo.getTimeZone()).thenReturn("CST");
        String[] fieldNames = new String[1];
        fieldNames[0] = "aa";

        TypeInformation typeInformation = mock(TypeInformation.class);
        when(typeInformation.getTypeClass()).thenReturn(Long.class);
        TypeInformation<?>[] fieldTypes = new TypeInformation[1];
        fieldTypes[0] = typeInformation;
        when(typeInfo.getFieldNames()).thenReturn(fieldNames);
        when(typeInfo.getFieldTypes()).thenReturn(fieldTypes);

        waterMarkerAssigner.assignWaterMarker(dataStream, typeInfo, sourceTableInfo);
    }

    @Test
    public void assignWaterMarker_fieldNotFound() {
        WaterMarkerAssigner waterMarkerAssigner = new WaterMarkerAssigner();
        AbstractSourceTableInfo sourceTableInfo = mock(AbstractSourceTableInfo.class);
        DataStream<Row> dataStream = mock(DataStream.class);
        RowTypeInfo typeInfo = mock(RowTypeInfo.class);

        when(sourceTableInfo.getEventTimeField()).thenReturn("nonExistField");
        when(sourceTableInfo.getMaxOutOrderness()).thenReturn(10);
        when(sourceTableInfo.getName()).thenReturn("myTable");

        String[] fieldNames = new String[]{"ts", "id", "value"};
        TypeInformation<?>[] fieldTypes = new TypeInformation[3];
        when(typeInfo.getFieldNames()).thenReturn(fieldNames);
        when(typeInfo.getFieldTypes()).thenReturn(fieldTypes);

        try {
            waterMarkerAssigner.assignWaterMarker(dataStream, typeInfo, sourceTableInfo);
            Assert.fail("Expected IllegalStateException");
        } catch (IllegalStateException e) {
            String msg = e.getMessage();
            Assert.assertTrue(msg.contains("myTable"));
            Assert.assertTrue(msg.contains("nonExistField"));
            Assert.assertTrue(msg.contains("ts"));
            Assert.assertTrue(msg.contains("id"));
            Assert.assertTrue(msg.contains("value"));
        }
    }

    @Test
    public void assignWaterMarker_unsupportedType() {
        WaterMarkerAssigner waterMarkerAssigner = new WaterMarkerAssigner();
        AbstractSourceTableInfo sourceTableInfo = mock(AbstractSourceTableInfo.class);
        DataStream<Row> dataStream = mock(DataStream.class);
        RowTypeInfo typeInfo = mock(RowTypeInfo.class);

        when(sourceTableInfo.getEventTimeField()).thenReturn("aa");
        when(sourceTableInfo.getMaxOutOrderness()).thenReturn(10);
        when(sourceTableInfo.getName()).thenReturn("myTable");
        when(sourceTableInfo.getTimeZone()).thenReturn("UTC");

        String[] fieldNames = new String[]{"aa"};
        TypeInformation typeInformation = mock(TypeInformation.class);
        when(typeInformation.getTypeClass()).thenReturn(String.class);
        TypeInformation<?>[] fieldTypes = new TypeInformation[]{typeInformation};
        when(typeInfo.getFieldNames()).thenReturn(fieldNames);
        when(typeInfo.getFieldTypes()).thenReturn(fieldTypes);

        try {
            waterMarkerAssigner.assignWaterMarker(dataStream, typeInfo, sourceTableInfo);
            Assert.fail("Expected IllegalArgumentException");
        } catch (IllegalArgumentException e) {
            String msg = e.getMessage();
            Assert.assertTrue(msg.contains("myTable"));
            Assert.assertTrue(msg.contains("aa"));
            Assert.assertTrue(msg.contains("Supported types"));
            Assert.assertTrue(msg.contains("unsupported type"));
        }
    }
}
