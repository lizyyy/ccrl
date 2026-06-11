## 1.格式：
```
CREATE TABLE tableName(
    colName colType,
    ...
    colNameX colType
 )WITH(
    type ='http', 
    url ='http://xxx:8080/test/returnAll'
    ,flag ='aa' 
    ,delay = '10' 
 );

```


## 3.表结构定义

|参数名称|含义|
|----|---|
| tableName| http表名称|
| colName | 列名称|
| colType | 列类型 [colType支持的类型](../colType.md)|

## 4.参数：

|参数名称|含义|是否必填|默认值|
|----|----|----|----|
|http |结果表插件类型，必须为http|是||
|url | 地址 |是||
|flag | 结果返回标识符|否||
|delay |每条结果数据之间延时时间 |否|默认20毫秒|
|maxNumRetries |POST请求失败后的最大重试次数。0表示不重试，-1表示无限重试 |否|默认3次|


## 5.样例：

```

-- {"name":"maqi","id":1001}
CREATE TABLE sourceIn (
    id int,
    name VARCHAR
)WITH(
    type  =  'kafka',  
    bootstrapServers  =  'localhost:9092',  
    topic ='test1'
 );

CREATE  TABLE  sinkOut  (
  id  int 
  , name varchar 
) WITH  (
  type ='http', 
  url ='http://xxx:8080/test/returnAll'
  ,flag ='aa' 
  ,delay = '10' 
);

insert into sinkOut select id,name from sourceIn;

 ```

发送数据：{"name":"maqi","id":1001}
</br>结果数据：
</br>1.flag不填或者为空串：{"name":"maqi","id":1001}
</br>2.flag有内容：{"flag":"11111111","name":"maqi","id":1001,"tableName":"sinkOut"}

## 6.重试与错误处理：

- 当HTTP POST返回非2xx状态码（如500）时，视为发送失败，触发重试
- 网络异常（IOException）同样触发重试
- 重试次数由`maxNumRetries`控制，每次重试间隔1秒
- 所有重试用完后仍然失败的记录计入脏数据指标（dtNumDirtyRecordsOut）
- 发送成功的记录计入输出指标（dtNumRecordsOut）
