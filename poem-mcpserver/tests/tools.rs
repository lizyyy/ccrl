use poem_mcpserver::{
    McpServer, Tools,
    content::Text,
    protocol::{
        JSON_RPC_VERSION,
        rpc::{Request, RequestId, Requests},
        tool::{ToolsCallRequest, ToolsListRequest},
    },
    tool::StructuredContent,
};
use schemars::JsonSchema;
use serde::Serialize;

struct TestTools {
    value: i32,
}

impl TestTools {
    fn new() -> Self {
        Self { value: 0 }
    }
}

#[derive(Debug, JsonSchema, Serialize)]
struct CustomResponse {
    a: i32,
    b: String,
}

#[Tools]
impl TestTools {
    /// Add a value to the current value.
    async fn add_value(&mut self, value: i32) -> Text<i32> {
        self.value += value;
        Text(self.value)
    }

    /// Get the current value.
    async fn get_value(&self) -> Text<i32> {
        Text(self.value)
    }

    /// Get a structured response.
    async fn structured_response(&self) -> StructuredContent<CustomResponse> {
        StructuredContent(CustomResponse {
            a: self.value,
            b: format!("Value is {}", self.value),
        })
    }
}

#[tokio::test]
async fn call_tool() {
    let tools = TestTools::new();
    let mut server = McpServer::new().tools(tools);

    let resp = server
        .handle_request(Request {
            jsonrpc: JSON_RPC_VERSION.to_string(),
            id: Some(RequestId::Int(1)),
            body: Requests::ToolsCall {
                params: ToolsCallRequest {
                    name: "add_value".to_string(),
                    arguments: serde_json::json!({
                        "value": 10,
                    }),
                },
            },
        })
        .await;
    assert_eq!(
        serde_json::to_value(&resp).unwrap(),
        serde_json::json!({
            "jsonrpc": "2.0",
            "id": 1,
            "result": {
                "content": [{"type": "text", "text": "10"}],
                "isError": false,
            },
        })
    );

    let resp = server
        .handle_request(Request {
            jsonrpc: JSON_RPC_VERSION.to_string(),
            id: Some(RequestId::Int(5)),
            body: Requests::ToolsCall {
                params: ToolsCallRequest {
                    name: "add_value".to_string(),
                    arguments: serde_json::json!({
                        "value": 30,
                    }),
                },
            },
        })
        .await;
    assert_eq!(
        serde_json::to_value(&resp).unwrap(),
        serde_json::json!({
            "jsonrpc": "2.0",
            "id": 5,
            "result": {
                "content": [{"type": "text", "text": "40"}],
                "isError": false,
            },
        })
    );

    let resp = server
        .handle_request(Request {
            jsonrpc: JSON_RPC_VERSION.to_string(),
            id: Some(RequestId::Int(7)),
            body: Requests::ToolsCall {
                params: ToolsCallRequest {
                    name: "get_value".to_string(),
                    arguments: serde_json::json!({}),
                },
            },
        })
        .await;
    assert_eq!(
        serde_json::to_value(&resp).unwrap(),
        serde_json::json!({
            "jsonrpc": "2.0",
            "id": 7,
            "result": {
                "content": [{"type": "text", "text": "40"}],
                "isError": false,
            },
        })
    );

    let resp = server
        .handle_request(Request {
            jsonrpc: JSON_RPC_VERSION.to_string(),
            id: Some(RequestId::Int(9)),
            body: Requests::ToolsCall {
                params: ToolsCallRequest {
                    name: "structured_response".to_string(),
                    arguments: serde_json::json!({}),
                },
            },
        })
        .await;
    assert_eq!(
        serde_json::to_value(&resp).unwrap(),
        serde_json::json!({
            "jsonrpc": "2.0",
            "id": 9,
            "result": {
                "content": [{"type": "text", "text": "{\"a\":40,\"b\":\"Value is 40\"}"}],
                "structuredContent": {"a": 40, "b": "Value is 40"},
                "isError": false,
            },
        })
    );
}

#[tokio::test]
async fn tool_list() {
    let tools = TestTools::new();
    let mut server = McpServer::new().tools(tools);

    let resp = server
        .handle_request(Request {
            jsonrpc: JSON_RPC_VERSION.to_string(),
            id: Some(RequestId::Int(1)),
            body: Requests::ToolsList {
                params: ToolsListRequest { cursor: None },
            },
        })
        .await;
    assert_eq!(
        serde_json::to_value(&resp).unwrap(),
        serde_json::json!({
            "jsonrpc": "2.0",
            "id": 1,
            "result": {
                "tools": [
                    {
                        "name": "add_value",
                        "description": "Add a value to the current value.",
                        "inputSchema": {
                            "$schema": "https://json-schema.org/draft/2020-12/schema",
                            "type": "object",
                            "properties": {
                                "value": {
                                    "format": "int32",
                                    "type": "integer",
                                },
                            },
                            "required": ["value"],
                            "title": "add_value_Request",
                        },
                    },
                    {
                        "name": "get_value",
                        "description": "Get the current value.",
                        "inputSchema": {
                            "$schema": "https://json-schema.org/draft/2020-12/schema",
                            "type": "object",
                            "properties": {},
                            "title": "get_value_Request",
                        },
                    },
                    {
                        "name": "structured_response",
                        "description": "Get a structured response.",
                        "inputSchema": {
                            "$schema": "https://json-schema.org/draft/2020-12/schema",
                            "type": "object",
                            "properties": {},
                            "title": "structured_response_Request",
                        },
                        "outputSchema": {
                            "$schema": "https://json-schema.org/draft/2020-12/schema",
                            "type": "object",
                            "properties": {
                                "a": {
                                    "format": "int32",
                                    "type": "integer",
                                },
                                "b": {
                                    "type": "string",
                                },
                            },
                            "required": ["a", "b"],
                            "title": "CustomResponse",
                        },
                    },
                ],
            },
        })
    );
}

#[tokio::test]
async fn disable_tools() {
    let tools = TestTools::new();
    let mut server = McpServer::new()
        .tools(tools)
        .disable_tools(["get_value", "structured_response"]);

    let resp = server
        .handle_request(Request {
            jsonrpc: JSON_RPC_VERSION.to_string(),
            id: Some(RequestId::Int(1)),
            body: Requests::ToolsList {
                params: ToolsListRequest { cursor: None },
            },
        })
        .await;
    assert_eq!(
        serde_json::to_value(&resp).unwrap(),
        serde_json::json!({
            "jsonrpc": "2.0",
            "id": 1,
            "result": {
                "tools": [
                    {
                        "name": "add_value",
                        "description": "Add a value to the current value.",
                        "inputSchema": {
                            "$schema": "https://json-schema.org/draft/2020-12/schema",
                            "type": "object",
                            "properties": {
                                "value": {
                                    "format": "int32",
                                    "type": "integer",
                                },
                            },
                            "required": ["value"],
                            "title": "add_value_Request",
                        },
                    },
                ],
            },
        })
    );
}

#[derive(JsonSchema, Serialize)]
struct StringList {
    items: Vec<String>,
}

struct CollectionTools;

#[Tools]
impl CollectionTools {
    async fn get_list(&self) -> StructuredContent<StringList> {
        StructuredContent(StringList {
            items: vec!["a".to_string(), "b".to_string()],
        })
    }
}

#[tokio::test]
async fn collection_schema() {
    let tools = CollectionTools;
    let mut server = McpServer::new().tools(tools);

    let resp = server
        .handle_request(Request {
            jsonrpc: JSON_RPC_VERSION.to_string(),
            id: Some(RequestId::Int(1)),
            body: Requests::ToolsList {
                params: ToolsListRequest { cursor: None },
            },
        })
        .await;

    let resp_json = serde_json::to_value(&resp).unwrap();
    let tools = resp_json["result"]["tools"].as_array().unwrap();
    let tool = &tools[0];

    assert_eq!(tool["name"], "get_list");

    let output_schema = &tool["outputSchema"];
    assert_eq!(output_schema["type"], "object");
    assert_eq!(output_schema["title"], "StringList");
    assert!(output_schema["properties"]["items"]["type"] == "array");
}

struct ManualSchemaTools;

impl poem_mcpserver::tool::Tools for ManualSchemaTools {
    fn instructions() -> &'static str {
        ""
    }

    fn list() -> Vec<poem_mcpserver::protocol::tool::Tool> {
        vec![poem_mcpserver::protocol::tool::Tool {
            name: "manual_schema",
            description: "Return schemas without macro normalization.",
            input_schema: serde_json::json!({
                "$schema": "https://json-schema.org/draft/2020-12/schema",
                "type": "object",
                "properties": {
                    "row_count": {
                        "type": "integer",
                        "format": "uint"
                    }
                },
                "$defs": {
                    "ChunkMeta": {
                        "type": "object",
                        "properties": {
                            "submit_count": {
                                "type": "integer",
                                "format": "uint32"
                            }
                        }
                    }
                }
            }),
            output_schema: Some(serde_json::json!({
                "$schema": "https://json-schema.org/draft/2020-12/schema",
                "type": "object",
                "properties": {
                    "updated_count": {
                        "type": "integer",
                        "format": "uint32"
                    }
                },
                "$defs": {
                    "ResultMeta": {
                        "type": "object",
                        "properties": {
                            "total_rows": {
                                "type": "integer",
                                "format": "uint"
                            }
                        }
                    }
                }
            })),
            meta: None,
        }]
    }

    async fn call(
        &mut self,
        _name: &str,
        _arguments: serde_json::Value,
    ) -> Result<
        poem_mcpserver::protocol::tool::ToolsCallResponse,
        poem_mcpserver::protocol::rpc::RpcError,
    > {
        unreachable!("not used in schema normalization test")
    }
}

#[tokio::test]
async fn manual_tool_schemas_are_normalized_server_side() {
    let tools = ManualSchemaTools;
    let mut server = McpServer::new().tools(tools);

    let resp = server
        .handle_request(Request {
            jsonrpc: JSON_RPC_VERSION.to_string(),
            id: Some(RequestId::Int(1)),
            body: Requests::ToolsList {
                params: ToolsListRequest { cursor: None },
            },
        })
        .await;

    let resp_json = serde_json::to_value(&resp).unwrap();
    let tool = &resp_json["result"]["tools"][0];

    assert!(
        tool["inputSchema"]["properties"]["row_count"]
            .get("format")
            .is_none()
    );
    assert!(
        tool["inputSchema"]["$defs"]["ChunkMeta"]["properties"]["submit_count"]
            .get("format")
            .is_none()
    );
    assert!(
        tool["outputSchema"]["properties"]["updated_count"]
            .get("format")
            .is_none()
    );
    assert!(
        tool["outputSchema"]["$defs"]["ResultMeta"]["properties"]["total_rows"]
            .get("format")
            .is_none()
    );
}

struct ArrayTools;

#[Tools]
impl ArrayTools {
    async fn array_ret(&self) -> StructuredContent<Vec<String>> {
        StructuredContent(vec![])
    }
}

#[tokio::test]
#[should_panic(
    expected = "Tool return type must be an object, but found array. Please wrap the return value in a struct."
)]
async fn test_array_panic() {
    let tools = ArrayTools;
    let mut server = McpServer::new().tools(tools);

    let _ = server
        .handle_request(Request {
            jsonrpc: JSON_RPC_VERSION.to_string(),
            id: Some(RequestId::Int(1)),
            body: Requests::ToolsList {
                params: ToolsListRequest { cursor: None },
            },
        })
        .await;
}

#[tokio::test]
async fn notification_tools_call_without_id_returns_none() {
    let tools = TestTools::new();
    let mut server = McpServer::new().tools(tools);

    // A tools/call request without an id is a notification and MUST NOT
    // produce a response (JSON-RPC 2.0 §4.1).
    let resp = server
        .handle_request(Request {
            jsonrpc: JSON_RPC_VERSION.to_string(),
            id: None,
            body: Requests::ToolsCall {
                params: ToolsCallRequest {
                    name: "add_value".to_string(),
                    arguments: serde_json::json!({"value": 10}),
                },
            },
        })
        .await;
    assert!(
        resp.is_none(),
        "tools/call notification (no id) must not produce a response"
    );
}

#[tokio::test]
async fn notification_tools_list_without_id_returns_none() {
    let tools = TestTools::new();
    let mut server = McpServer::new().tools(tools);

    // A tools/list request without an id is a notification and MUST NOT
    // produce a response (JSON-RPC 2.0 §4.1).
    let resp = server
        .handle_request(Request {
            jsonrpc: JSON_RPC_VERSION.to_string(),
            id: None,
            body: Requests::ToolsList {
                params: ToolsListRequest { cursor: None },
            },
        })
        .await;
    assert!(
        resp.is_none(),
        "tools/list notification (no id) must not produce a response"
    );
}

#[tokio::test]
async fn batch_mixed_notifications_and_requests() {
    use poem_mcpserver::protocol::rpc::BatchRequest;
    use serde_json::json;

    let tools = TestTools::new();
    let mut server = McpServer::new().tools(tools);

    // Parse a batch containing both notifications (no id) and regular requests
    let batch: BatchRequest = serde_json::from_value(json!([
        {
            "jsonrpc": "2.0",
            "method": "notifications/initialized"
        },
        {
            "jsonrpc": "2.0",
            "id": 1,
            "method": "tools/list",
            "params": {}
        },
        {
            "jsonrpc": "2.0",
            "method": "tools/call",
            "params": {
                "name": "add_value",
                "arguments": {"value": 5}
            }
        },
        {
            "jsonrpc": "2.0",
            "id": 2,
            "method": "tools/call",
            "params": {
                "name": "get_value",
                "arguments": {}
            }
        }
    ]))
    .expect("parse batch request");

    // Process each request and collect responses (simulating what the transport
    // layer does). Only requests with an id should produce responses.
    let mut responses = vec![];
    for request in batch.into_iter() {
        if let Some(resp) = server.handle_request(request).await {
            responses.push(resp);
        }
    }

    // Should have exactly 2 responses (for id=1 and id=2), not 4
    assert_eq!(
        responses.len(),
        2,
        "batch with 2 notifications and 2 requests should produce exactly 2 responses"
    );

    // Verify the first response is for tools/list (id=1)
    let resp1_value = serde_json::to_value(&responses[0]).unwrap();
    assert_eq!(resp1_value["id"], 1);
    assert!(resp1_value["result"]["tools"].is_array());

    // Verify the second response is for tools/call (id=2).
    // Note: The notification tools/call (without id) was not executed, so the
    // value is still 0. Notifications are not processed, only requests with ids.
    let resp2_value = serde_json::to_value(&responses[1]).unwrap();
    assert_eq!(resp2_value["id"], 2);
    assert_eq!(resp2_value["result"]["content"][0]["text"], "0");
}
