use crate::{Module, Request, Response, Router};
use std::boxed::Box;
use std::sync::OnceLock;

const MAX_MESSAGE_SIZE: usize = 1024 * 1024;

// Stores the router for the lifetime of the WASM instance.
static ROUTER: OnceLock<Router> = OnceLock::new();

#[doc(hidden)]
pub fn allocate(size: usize) -> *mut u8 {
    let buffer = vec![0u8; size].into_boxed_slice();
    Box::into_raw(buffer) as *mut u8
}

#[doc(hidden)]
pub unsafe fn deallocate(ptr: *mut u8, size: usize) {
    if ptr.is_null() {
        return;
    }

    let slice = std::ptr::slice_from_raw_parts_mut(ptr, size);

    unsafe {
        drop(Box::from_raw(slice));
    }
}

// Called once by the Go host after instantiating the WASM module.
#[doc(hidden)]
pub fn initialize<M: Module + Default>() -> i32 {
    let module = M::default();

    let mut router = Router::new();
    module.register(&mut router);

    match ROUTER.set(router) {
        Ok(()) => 0,
        Err(_) => 1,
    }
}

// Returns the module's registered routes as JSON.
#[doc(hidden)]
pub fn get_routes() -> u64 {
    let router = match ROUTER.get() {
        Some(router) => router,
        None => return 0,
    };

    let routes = router.route_info();

    let bytes = match serde_json::to_vec(&routes) {
        Ok(bytes) => bytes,
        Err(_) => return 0,
    };

    serialize_bytes(bytes)
}

#[doc(hidden)]
pub unsafe fn dispatch(ptr: *mut u8, len: usize) -> u64 {
    if ptr.is_null() || len > MAX_MESSAGE_SIZE {
        return 0;
    }

    let input = unsafe {
        std::slice::from_raw_parts(ptr, len)
    };

    let request: Request = match serde_json::from_slice(input) {
        Ok(request) => request,
        Err(_) => {
            return serialize_response(
                Response::new(400, "Invalid request"),
            );
        }
    };

    let router = match ROUTER.get() {
        Some(router) => router,
        None => {
            return serialize_response(
                Response::new(503, "Module not initialized"),
            );
        }
    };

    let response = router.handle(request);

    serialize_response(response)
}

fn serialize_response(response: Response) -> u64 {
    let bytes = match serde_json::to_vec(&response) {
        Ok(bytes) => bytes,
        Err(_) => return 0,
    };

    serialize_bytes(bytes)
}

fn serialize_bytes(bytes: Vec<u8>) -> u64 {
    if bytes.len() > MAX_MESSAGE_SIZE {
        return 0;
    }

    let length = bytes.len() as u32;
    let buffer = bytes.into_boxed_slice();
    let pointer = Box::into_raw(buffer) as *mut u8;

    let address = pointer as u32;

    ((address as u64) << 32) | (length as u64)
}