use platform_sdk::{Module, Request, Response, Router};
use serde_json::json;

#[derive(Default)]
struct ExampleModule;

impl Module for ExampleModule {
    fn register(&self, router: &mut Router) {
        router.get("/hello", hello);
        router.get("/query", query);
    }
}

fn hello(_request: Request) -> Response {
    Response::json(
        200,
        r#"{"message":"Rust works!!!"}"#,
    )
}

fn query(request: Request) -> Response {
    let page = request.query("page");
    let tags = request.query_all("tag");

    let result = json!({
        "page": page,
        "tags": tags,
    });

    Response::json(200, &result.to_string())
}

platform_sdk::export_module!(ExampleModule);