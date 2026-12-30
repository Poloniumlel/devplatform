
use serde::Serialize;
use std::collections::BTreeMap;

#[derive(Debug, Serialize)]
pub struct Response {
    pub status: u16,
    pub headers: BTreeMap<String, Vec<String>>,
    pub body: String,
}

impl Response {
    pub fn new(status: u16, body: impl Into<String>) -> Self {
        Self {
            status,
            headers: BTreeMap::new(),
            body: body.into(),
        }
    }

    pub fn json(status: u16, body: impl Into<String>) -> Self {
        let mut headers = BTreeMap::new();

        headers.insert(
            "Content-Type".to_string(),
            vec!["application/json".to_string()],
        );

        Self {
            status,
            headers,
            body: body.into(),
        }
    }
}
