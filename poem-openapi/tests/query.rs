use poem::{
    Error,
    http::{Method, StatusCode},
    test::TestClient,
};
use poem_openapi::{
    ApiResponse, OpenApi, OpenApiService,
    param::Query,
    payload::{Json, PlainText},
    registry::MetaApi,
    types::{MaybeUndefined, ToJSON},
};
use serde_json::Value;

#[tokio::test]
async fn query_explode_false() {
    #[derive(ApiResponse)]
    #[oai(bad_request_handler = "bad_request_handler")]
    enum MyResponse {
        /// Ok
        #[oai(status = 200)]
        Ok(Json<Option<Value>>),
        /// Bad Request
        #[oai(status = 400)]
        BadRequest(PlainText<String>),
    }

    fn bad_request_handler(err: Error) -> MyResponse {
        MyResponse::BadRequest(PlainText(format!("!!! {err}")))
    }

    const fn none<T>() -> MaybeUndefined<T> {
        MaybeUndefined::Undefined
    }

    struct Api;

    #[OpenApi]
    impl Api {
        #[oai(path = "/abc", method = "post")]
        async fn test(
            &self,
            #[oai(explode = false, default = "none::<Vec<u32>>")] fields: Query<
                MaybeUndefined<Vec<u32>>,
            >,
        ) -> MyResponse {
            MyResponse::Ok(Json(fields.0.to_json()))
        }
    }

    let meta: MetaApi = Api::meta().remove(0);
    assert_eq!(meta.paths[0].path, "/abc");
    assert_eq!(meta.paths[0].operations[0].method, Method::POST);

    let ep = OpenApiService::new(Api, "test", "1.0");
    let cli = TestClient::new(ep);

    let resp = cli.post("/abc").query("fields", &"1,2,3").send().await;
    resp.assert_status_is_ok();
    resp.assert_json(&[1, 2, 3]).await;

    let resp = cli.post("/abc").query("fields", &"").send().await;
    resp.assert_status(StatusCode::BAD_REQUEST);

    let resp = cli.post("/abc").send().await;
    resp.assert_status_is_ok();
    resp.assert_json(Value::Null).await;
}

#[tokio::test]
async fn query_explode_false_missing_param() {
    #[derive(ApiResponse)]
    #[oai(bad_request_handler = "bad_request_handler")]
    enum MyResponse {
        /// Ok
        #[oai(status = 200)]
        Ok(Json<Option<Value>>),
        /// Bad Request
        #[oai(status = 400)]
        BadRequest(PlainText<String>),
    }

    fn bad_request_handler(err: Error) -> MyResponse {
        MyResponse::BadRequest(PlainText(format!("!!! {err}")))
    }

    struct Api;

    #[OpenApi]
    impl Api {
        /// Test with plain Vec (required)
        #[oai(path = "/vec", method = "get")]
        async fn vec_endpoint(
            &self,
            #[oai(explode = false)] fields: Query<Vec<u32>>,
        ) -> MyResponse {
            MyResponse::Ok(Json(fields.0.to_json()))
        }

        /// Test with Option<Vec>
        #[oai(path = "/opt", method = "get")]
        async fn opt_endpoint(
            &self,
            #[oai(explode = false)] fields: Query<Option<Vec<u32>>>,
        ) -> MyResponse {
            MyResponse::Ok(Json(fields.0.to_json()))
        }

        /// Test with MaybeUndefined<Vec>
        #[oai(path = "/mu", method = "get")]
        async fn mu_endpoint(
            &self,
            #[oai(explode = false)] fields: Query<MaybeUndefined<Vec<u32>>>,
        ) -> MyResponse {
            MyResponse::Ok(Json(fields.0.to_json()))
        }
    }

    let ep = OpenApiService::new(Api, "test", "1.0");
    let cli = TestClient::new(ep);

    // --- Vec<u32>: missing param → empty vec (no panic) ---
    let resp = cli.get("/vec").send().await;
    resp.assert_status_is_ok();
    resp.assert_json(&[] as &[u32]).await;

    // Vec<u32>: present with values
    let resp = cli.get("/vec").query("fields", &"10,20,30").send().await;
    resp.assert_status_is_ok();
    resp.assert_json(&[10, 20, 30]).await;

    // Vec<u32>: empty string → bad request (cannot parse "" as u32)
    let resp = cli.get("/vec").query("fields", &"").send().await;
    resp.assert_status(StatusCode::BAD_REQUEST);

    // --- Option<Vec<u32>>: missing param → None ---
    let resp = cli.get("/opt").send().await;
    resp.assert_status_is_ok();
    resp.assert_json(Value::Null).await;

    // Option<Vec<u32>>: present with values
    let resp = cli.get("/opt").query("fields", &"1,2").send().await;
    resp.assert_status_is_ok();
    resp.assert_json(&[1, 2]).await;

    // --- MaybeUndefined<Vec<u32>>: missing param → Undefined (null) ---
    let resp = cli.get("/mu").send().await;
    resp.assert_status_is_ok();
    resp.assert_json(Value::Null).await;

    // MaybeUndefined<Vec<u32>>: present with values
    let resp = cli.get("/mu").query("fields", &"5,6").send().await;
    resp.assert_status_is_ok();
    resp.assert_json(&[5, 6]).await;
}
