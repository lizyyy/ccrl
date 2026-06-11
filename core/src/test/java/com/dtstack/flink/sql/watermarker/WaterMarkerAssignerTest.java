package com.dtstack.flink.sql.watermarker;

import com.dtstack.flink.sql.table.AbstractSourceTableInfo;
import org.apache.flink.api.common.typeinfo.TypeInformation;
import org.apache.flink.api.java.typeutils.RowTypeInfo;
import org.apache.flink.streaming.api.datastream.DataStream;
import org.apache.flink.types.Row;
import org.junit.Assert;
import org.junit.Test;

import java.sql.Timestamp;

import static org.mockito.Mockito.mock;
import static org.mockito.Mockito.verify;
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
    public void assignWaterMarker_noEventTime_returnsOriginalStream(){
        WaterMarkerAssigner waterMarkerAssigner = new WaterMarkerAssigner();
        AbstractSourceTableInfo sourceTableInfo = mock(AbstractSourceTableInfo.class);
        DataStream<Row> dataStream = mock(DataStream.class);
        RowTypeInfo typeInfo = mock(RowTypeInfo.class);

        when(sourceTableInfo.getEventTimeField()).thenReturn(null);
        when(typeInfo.getFieldNames()).thenReturn(new String[]{"f1"});
        when(typeInfo.getFieldTypes()).thenReturn(new TypeInformation[]{mock(TypeInformation.class)});

        DataStream result = waterMarkerAssigner.assignWaterMarker(dataStream, typeInfo, sourceTableInfo);
        Assert.assertSame(dataStream, result);

        when(sourceTableInfo.getEventTimeField()).thenReturn("");
        result = waterMarkerAssigner.assignWaterMarker(dataStream, typeInfo, sourceTableInfo);
        Assert.assertSame(dataStream, result);
    }

    @Test
    public void assignWaterMarker_timestampType(){
        WaterMarkerAssigner waterMarkerAssigner = new WaterMarkerAssigner();
        AbstractSourceTableInfo sourceTableInfo = mock(AbstractSourceTableInfo.class);
        DataStream<Row> dataStream = mock(DataStream.class);
        RowTypeInfo typeInfo = mock(RowTypeInfo.class);

        when(sourceTableInfo.getEventTimeField()).thenReturn("ts");
        when(sourceTableInfo.getMaxOutOrderness()).thenReturn(5);
        when(sourceTableInfo.getName()).thenReturn("my_table");
        when(sourceTableInfo.getTimeZone()).thenReturn("UTC");

        String[] fieldNames = new String[]{"id", "ts", "name"};
        TypeInformation tsTypeInfo = mock(TypeInformation.class);
        when(tsTypeInfo.getTypeClass()).thenReturn(Timestamp.class);
        TypeInformation<?>[] fieldTypes = new TypeInformation[]{
                mock(TypeInformation.class), tsTypeInfo, mock(TypeInformation.class)
        };
        when(typeInfo.getFieldNames()).thenReturn(fieldNames);
        when(typeInfo.getFieldTypes()).thenReturn(fieldTypes);

        waterMarkerAssigner.assignWaterMarker(dataStream, typeInfo, sourceTableInfo);
        verify(dataStream).assignTimestampsAndWatermarks(org.mockito.ArgumentMatchers.any());
    }

    @Test
    public void assignWaterMarker_fieldNotFound_throwsWithDetails(){
        WaterMarkerAssigner waterMarkerAssigner = new WaterMarkerAssigner();
        AbstractSourceTableInfo sourceTableInfo = mock(AbstractSourceTableInfo.class);
        DataStream<Row> dataStream = mock(DataStream.class);
        RowTypeInfo typeInfo = mock(RowTypeInfo.class);

        when(sourceTableInfo.getEventTimeField()).thenReturn("nonexistent_field");
        when(sourceTableInfo.getMaxOutOrderness()).thenReturn(10);
        when(sourceTableInfo.getName()).thenReturn("orders");
        when(sourceTableInfo.getTimeZone()).thenReturn("UTC");

        String[] fieldNames = new String[]{"id", "amount", "create_time"};
        TypeInformation<?>[] fieldTypes = new TypeInformation[]{
                mock(TypeInformation.class), mock(TypeInformation.class), mock(TypeInformation.class)
        };
        when(typeInfo.getFieldNames()).thenReturn(fieldNames);
        when(typeInfo.getFieldTypes()).thenReturn(fieldTypes);

        try {
            waterMarkerAssigner.assignWaterMarker(dataStream, typeInfo, sourceTableInfo);
            Assert.fail("Expected IllegalStateException");
        } catch (IllegalStateException e) {
            String msg = e.getMessage();
            Assert.assertTrue("Should contain configured field name", msg.contains("nonexistent_field"));
            Assert.assertTrue("Should contain table name", msg.contains("orders"));
            Assert.assertTrue("Should contain available fields", msg.contains("id"));
            Assert.assertTrue("Should contain available fields", msg.contains("amount"));
            Assert.assertTrue("Should contain available fields", msg.contains("create_time"));
        }
    }

    @Test
    public void assignWaterMarker_unsupportedType_throwsWithDetails(){
        WaterMarkerAssigner waterMarkerAssigner = new WaterMarkerAssigner();
        AbstractSourceTableInfo sourceTableInfo = mock(AbstractSourceTableInfo.class);
        DataStream<Row> dataStream = mock(DataStream.class);
        RowTypeInfo typeInfo = mock(RowTypeInfo.class);

        when(sourceTableInfo.getEventTimeField()).thenReturn("amount");
        when(sourceTableInfo.getMaxOutOrderness()).thenReturn(10);
        when(sourceTableInfo.getName()).thenReturn("transactions");
        when(sourceTableInfo.getTimeZone()).thenReturn("UTC");

        String[] fieldNames = new String[]{"id", "amount"};
        TypeInformation stringTypeInfo = mock(TypeInformation.class);
        when(stringTypeInfo.getTypeClass()).thenReturn(String.class);
        TypeInformation intTypeInfo = mock(TypeInformation.class);
        when(intTypeInfo.getTypeClass()).thenReturn(Integer.class);
        TypeInformation<?>[] fieldTypes = new TypeInformation[]{stringTypeInfo, intTypeInfo};
        when(typeInfo.getFieldNames()).thenReturn(fieldNames);
        when(typeInfo.getFieldTypes()).thenReturn(fieldTypes);

        try {
            waterMarkerAssigner.assignWaterMarker(dataStream, typeInfo, sourceTableInfo);
            Assert.fail("Expected IllegalArgumentException");
        } catch (IllegalArgumentException e) {
            String msg = e.getMessage();
            Assert.assertTrue("Should contain actual type", msg.contains("java.lang.Integer"));
            Assert.assertTrue("Should contain field name", msg.contains("amount"));
            Assert.assertTrue("Should contain table name", msg.contains("transactions"));
            Assert.assertTrue("Should mention supported types", msg.contains("Timestamp"));
            Assert.assertTrue("Should mention supported types", msg.contains("Long"));
        }
    }
}
