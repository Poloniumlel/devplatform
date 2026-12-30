use serde::Deserialize;
use std::collections::HashMap;

#[derive(Debug, Deserialize)]
pub struct Request {
    pub method: String,
    pub path: String,
    pub query: HashMap<String, Vec<String>>,
    pub headers: HashMap<String, Vec<String>>,
    pub body: String,
}


impl Request {
    pub fn query(&self, key: &str) -> Option<&str> {
        self.query
            .get(key)?
            .first()
            .map(String::as_str)
    }

    pub fn query_all(&self, key: &str) -> &[String] {
        self.query
            .get(key)
            .map(Vec::as_slice)
            .unwrap_or(&[])
    }
}