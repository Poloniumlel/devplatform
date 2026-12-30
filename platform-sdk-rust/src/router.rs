use crate::{Request, Response};
use serde::Serialize;

type Handler = fn(Request) -> Response;

#[derive(Debug, Serialize)]
pub struct RouteInfo {
    pub method: String,
    pub path: String,
}

struct Route {
    method: String,
    path: String,
    handler: Handler,
}

pub struct Router {
    routes: Vec<Route>,
}

impl Router {
    pub fn new() -> Self {
        Self {
            routes: Vec::new(),
        }
    }

    pub fn get(&mut self, path: &str, handler: Handler) {
        self.add("GET", path, handler);
    }

    pub fn post(&mut self, path: &str, handler: Handler) {
        self.add("POST", path, handler);
    }

    pub fn put(&mut self, path: &str, handler: Handler) {
        self.add("PUT", path, handler);
    }

    pub fn delete(&mut self, path: &str, handler: Handler) {
        self.add("DELETE", path, handler);
    }

    fn add(&mut self, method: &str, path: &str, handler: Handler) {
        self.routes.push(Route {
            method: method.to_string(),
            path: path.to_string(),
            handler,
        });
    }

    pub fn route_info(&self) -> Vec<RouteInfo> {
        self.routes
            .iter()
            .map(|route| RouteInfo {
                method: route.method.clone(),
                path: route.path.clone(),
            })
            .collect()
    }

    pub fn handle(&self, request: Request) -> Response {
        let path_exists = self.routes.iter().any(|route| {
            route.path == request.path
        });

        if let Some(route) = self.routes.iter().find(|route| {
            route.path == request.path
                && route.method == request.method
        }) {
            return (route.handler)(request);
        }

        if path_exists {
            Response::new(405, "Method Not Allowed")
        } else {
            Response::new(404, "Not Found")
        }
    }
}

impl Default for Router {
    fn default() -> Self {
        Self::new()
    }
}