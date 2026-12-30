
#[no_mangle]
pub extern "C" fn alloc(size: usize) -> *mut u8 {
    let buffer = vec![0u8; size].into_boxed_slice();
    Box::into_raw(buffer) as *mut u8
}

#[no_mangle]
pub unsafe extern "C" fn dealloc(ptr: *mut u8, size: usize) {
    if ptr.is_null() {
        return;
    }

    let slice = std::ptr::slice_from_raw_parts_mut(ptr, size);
    drop(Box::from_raw(slice));
}

#[no_mangle]
pub unsafe extern "C" fn handle_request(
    ptr: *mut u8,
    len: usize,
) -> u64 {
    if ptr.is_null() {
        return 0;
    }

    let request = std::slice::from_raw_parts(ptr, len);

    let request: serde_json::Value =
        match serde_json::from_slice(request) {
            Ok(value) => value,
            Err(_) => return 0,
        };

    let path = request["path"]
        .as_str()
        .unwrap_or("/");

    let response = if path == "/hello" {
        r#"{"status":200,"headers":{"Content-Type":["application/json"]},"body":"{\"message\":\"Hello from Rust WASM!\"}"}"#
    } else {
        r#"{"status":404,"headers":{"Content-Type":["text/plain"]},"body":"Not found"}"#
    };

    let response = response.as_bytes().to_vec().into_boxed_slice();
    let response_len = response.len();
    let response_ptr = Box::into_raw(response) as *mut u8;

    let pointer = response_ptr as u32 as u64;
    let length = response_len as u32 as u64;

    (pointer << 32) | length
}
