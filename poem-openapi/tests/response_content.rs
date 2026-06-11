use poem::{IntoResponse, http::StatusCode, test::TestClient};
use poem_openapi::{
    ApiResponse, Object, OpenApi, OpenApiService, ResponseContent,
    payload::{Binary, Json, Payload, PlainText},
    registry::{MetaApi, MetaMediaType, MetaResponse, MetaResponses, Registry},
};

#[derive(ResponseContent)]
enum MyResponseContent {
    A(Json<i32>),
    B(PlainText<String>),
    C(Binary<Vec<u8>>),
}

#[tokio::test]
async fn meta() {
    let media_types: Vec<MetaMediaType> = MyResponseContent::media_types();
    assert_eq!(
        media_types,
        vec![
            MetaMediaType {
                content_type: <Json<i32>>::CONTENT_TYPE,
                schema: <Json<i32>>::schema_ref()
            },
            MetaMediaType {
                content_type: <PlainText<String>>::CONTENT_TYPE,
                schema: <PlainText<String>>::schema_ref()
            },
            MetaMediaType {
                content_type: <Binary<Vec<u8>>>::CONTENT_TYPE,
                schema: <Binary<Vec<u8>>>::schema_ref()
            }
        ]
    );
}

#[tokio::test]
async fn into_response() {
    let resp = MyResponseContent::A(Json(100)).into_response();
    assert_eq!(resp.status(), StatusCode::OK);
    assert_eq!(resp.into_body().into_string().await.unwrap(), "100");

    let resp = MyResponseContent::B(PlainText("abc".to_string())).into_response();
    assert_eq!(resp.status(), StatusCode::OK);
    assert_eq!(resp.into_body().into_string().await.unwrap(), "abc");

    let resp = MyResponseContent::C(Binary(vec![1, 2, 3])).into_response();
    assert_eq!(resp.status(), StatusCode::OK);
    assert_eq!(resp.into_body().into_vec().await.unwrap(), vec![1, 2, 3]);
}

#[tokio::test]
async fn use_in_api_response() {
    #[derive(ApiResponse)]
    enum MyResponse {
        #[oai(status = 200)]
        Ok(MyResponseContent),
    }

    assert_eq!(
        MyResponse::meta(),
        MetaResponses {
            responses: vec![MetaResponse {
                description: "",
                status: Some(200),
                status_range: None,
                content: MyResponseContent::media_types(),
                headers: vec![]
            }]
        }
    );

    let resp = MyResponse::Ok(MyResponseContent::A(Json(100))).into_response();
    assert_eq!(resp.status(), StatusCode::OK);
    assert_eq!(resp.into_body().into_string().await.unwrap(), "100");
}

#[tokio::test]
async fn content_type() {
    #[derive(ResponseContent)]
    enum MyResp {
        #[oai(content_type = "application/json2")]
        A(Json<i32>),
    }

    assert_eq!(
        MyResp::media_types(),
        vec![MetaMediaType {
            content_type: "application/json2",
            schema: <Json<i32>>::schema_ref()
        }]
    );

    let resp = MyResp::A(Json(100)).into_response();
    assert_eq!(resp.status(), StatusCode::OK);
    assert_eq!(resp.content_type(), Some("application/json2"));
}

#[tokio::test]
async fn actual_type() {
    #[derive(Debug, Object)]
    struct MyObj {
        value: i32,
    }

    #[derive(Debug, ResponseContent)]
    enum MyRespContent {
        #[oai(actual_type = "Json<MyObj>")]
        A(Binary<Vec<u8>>),
    }

    #[derive(Debug, ApiResponse)]
    enum MyResponse {
        /// Ok
        #[oai(status = 200)]
        Ok(MyRespContent),
    }

    struct Api;

    #[OpenApi]
    impl Api {
        #[oai(path = "/", method = "get")]
        async fn test(&self) -> MyResponse {
            MyResponse::Ok(MyRespContent::A(Binary(b"{ \"value\": 100 }".to_vec())))
        }
    }

    let meta: MetaApi = Api::meta().remove(0);
    assert_eq!(meta.paths[0].path, "/");

    let operator = &meta.paths[0].operations[0];
    let response = &operator.responses.responses[0];

    assert_eq!(response.status, Some(200));

    let media = &response.content[0];
    assert_eq!(media.content_type, "application/json; charset=utf-8");
    assert_eq!(media.schema, <Json<MyObj>>::schema_ref());

    let ep = OpenApiService::new(Api, "test", "1.0");
    let cli = TestClient::new(ep);
    let resp = cli.get("/").send().await;

    resp.assert_content_type("application/json; charset=utf-8");
    resp.assert_json(&serde_json::json!({ "value": 100 })).await;

    let mut registry = Registry::new();
    Api::register(&mut registry);
    let type_name: Vec<&String> = registry.schemas.keys().collect();
    assert_eq!(&type_name, &["MyObj"]);
}

/// Regression test: `actual_type` must keep OpenAPI docs and runtime responses
/// in sync, and schema registration must capture every type that appears in
/// the spec.
///
/// The derive used to generate `register()` with `Payload::register` instead
/// of `ResponseContent::register`.  While `Payload` types still work through
/// the blanket impl (`impl<T: Payload> ResponseContent for T`), the two
/// derives (`ResponseContent` and `ApiResponse`) were inconsistent: the
/// latter already used `ResponseContent::register`.  The fix aligns them and
/// makes `ResponseContent`'s generated `register()` strictly more general.
///
/// This test verifies the end-to-end contract for a `ResponseContent` enum
/// that mixes plain `Payload` variants with `actual_type` variants:
///
///   - OpenAPI metadata (content types + schemas) matches the declared types
///   - Schema registration captures every referenced complex type
///   - Runtime HTTP responses carry the correct content type and body
///   - The same enum, when used inside `ApiResponse` + `OpenApi`, produces a
///     consistent spec AND correct responses over the wire.
#[tokio::test]
async fn actual_type_mixed_variants_consistency() {
    #[derive(Debug, Object)]
    struct Success {
        value: i32,
    }

    #[derive(Debug, Object)]
    struct Error {
        message: String,
    }

    #[derive(Debug, ResponseContent)]
    enum Mixed {
        // Normal variant — no actual_type.
        Normal(Json<Success>),
        // actual_type: runtime is Binary, spec says Json<Success>.
        #[oai(actual_type = "Json<Success>")]
        RawOk(Binary<Vec<u8>>),
        // actual_type: runtime is Binary, spec says Json<Error>.
        #[oai(actual_type = "Json<Error>")]
        RawErr(Binary<Vec<u8>>),
        // Plain variant.
        Text(PlainText<String>),
    }

    // --- OpenAPI metadata: content types and schemas ----------------------
    let media = Mixed::media_types();
    assert_eq!(media.len(), 4);

    assert_eq!(media[0].content_type, "application/json; charset=utf-8");
    assert_eq!(media[0].schema, <Json<Success>>::schema_ref());

    assert_eq!(media[1].content_type, "application/json; charset=utf-8");
    assert_eq!(
        media[1].schema,
        <Json<Success>>::schema_ref(),
        "actual_type variant must advertise actual_type's schema"
    );

    assert_eq!(media[2].content_type, "application/json; charset=utf-8");
    assert_eq!(
        media[2].schema,
        <Json<Error>>::schema_ref(),
        "actual_type variant must advertise actual_type's schema"
    );

    assert_eq!(media[3].content_type, "text/plain; charset=utf-8");
    assert_eq!(media[3].schema, <PlainText<String>>::schema_ref());

    // --- Schema registration: both Success and Error must appear ----------
    let mut registry = Registry::new();
    Mixed::register(&mut registry);
    let registered: Vec<&String> = registry.schemas.keys().collect();
    assert!(
        registered.contains(&&"Success".to_string()),
        "Success must be registered, got: {registered:?}"
    );
    assert!(
        registered.contains(&&"Error".to_string()),
        "Error must be registered, got: {registered:?}"
    );

    // --- Runtime responses ------------------------------------------------

    // Normal variant
    let resp = Mixed::Normal(Json(Success { value: 42 })).into_response();
    assert_eq!(resp.content_type(), Some("application/json; charset=utf-8"));
    let body: serde_json::Value = serde_json::from_str(&resp.into_body().into_string().await.unwrap()).unwrap();
    assert_eq!(body, serde_json::json!({"value": 42}));

    // actual_type RawOk: runtime body is raw bytes, content type overridden to JSON
    let resp = Mixed::RawOk(Binary(b"{\"value\":99}".to_vec())).into_response();
    assert_eq!(
        resp.content_type(),
        Some("application/json; charset=utf-8"),
        "actual_type must override runtime content type"
    );
    let body: serde_json::Value = serde_json::from_str(&resp.into_body().into_string().await.unwrap()).unwrap();
    assert_eq!(body, serde_json::json!({"value": 99}));

    // actual_type RawErr: same pattern, different type
    let resp = Mixed::RawErr(Binary(b"{\"message\":\"fail\"}".to_vec())).into_response();
    assert_eq!(
        resp.content_type(),
        Some("application/json; charset=utf-8"),
        "actual_type must override runtime content type"
    );
    let body: serde_json::Value = serde_json::from_str(&resp.into_body().into_string().await.unwrap()).unwrap();
    assert_eq!(body, serde_json::json!({"message": "fail"}));

    // Plain text variant
    let resp = Mixed::Text(PlainText("hello".into())).into_response();
    assert_eq!(resp.content_type(), Some("text/plain; charset=utf-8"));
    assert_eq!(resp.into_body().into_string().await.unwrap(), "hello");

    // --- End-to-end: use inside ApiResponse + OpenApi ---------------------
    #[derive(Debug, ApiResponse)]
    enum MixedResp {
        #[oai(status = 200)]
        Ok(Mixed),
    }

    struct Api;

    #[OpenApi]
    impl Api {
        #[oai(path = "/normal", method = "get")]
        async fn normal(&self) -> MixedResp {
            MixedResp::Ok(Mixed::Normal(Json(Success { value: 1 })))
        }

        #[oai(path = "/raw", method = "get")]
        async fn raw(&self) -> MixedResp {
            MixedResp::Ok(Mixed::RawOk(Binary(b"{\"value\":2}".to_vec())))
        }
    }

    let meta = <Api as poem_openapi::OpenApi>::meta().remove(0);

    // Both endpoints advertise the same Mixed content.
    for op in &meta.paths {
        let content = &op.operations[0].responses.responses[0].content;
        assert!(
            content.iter().any(|m| m.schema == <Json<Success>>::schema_ref()),
            "endpoint {} must expose Success schema",
            op.path
        );
    }

    // Registry must contain both Success and Error (from Mixed::register).
    let mut registry = Registry::new();
    <Api as poem_openapi::OpenApi>::register(&mut registry);
    let registered: Vec<&String> = registry.schemas.keys().collect();
    assert!(registered.contains(&&"Success".to_string()));
    assert!(registered.contains(&&"Error".to_string()));

    // Hit the endpoints and verify runtime responses.
    let ep = OpenApiService::new(Api, "test", "1.0");
    let cli = TestClient::new(ep);

    let resp = cli.get("/normal").send().await;
    resp.assert_status(StatusCode::OK);
    resp.assert_content_type("application/json; charset=utf-8");
    resp.assert_json(&serde_json::json!({"value": 1})).await;

    let resp = cli.get("/raw").send().await;
    resp.assert_status(StatusCode::OK);
    resp.assert_content_type("application/json; charset=utf-8");
    resp.assert_json(&serde_json::json!({"value": 2})).await;
}
