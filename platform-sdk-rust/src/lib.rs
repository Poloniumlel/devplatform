
pub mod abi;

mod module;
mod request;
mod response;
mod router;

pub use module::Module;
pub use request::Request;
pub use response::Response;
pub use router::{RouteInfo, Router};

/// Generates the WASM exports required by the platform.
///
/// The module type must implement `Module` and `Default`.
#[macro_export]
macro_rules! export_module {
    ($module:ty) => {
        #[unsafe(no_mangle)]
        pub extern "C" fn alloc(size: usize) -> *mut u8 {
            $crate::abi::allocate(size)
        }

        #[unsafe(no_mangle)]
        pub unsafe extern "C" fn dealloc(
            ptr: *mut u8,
            size: usize,
        ) {
            unsafe {
                $crate::abi::deallocate(ptr, size);
            }
        }

        #[unsafe(no_mangle)]
        pub extern "C" fn module_init() -> i32 {
            $crate::abi::initialize::<$module>()
        }

        #[unsafe(no_mangle)]
        pub extern "C" fn get_routes() -> u64 {
            $crate::abi::get_routes()
        }

        #[unsafe(no_mangle)]
        pub unsafe extern "C" fn handle_request(
            ptr: *mut u8,
            len: usize,
        ) -> u64 {
            unsafe {
                $crate::abi::dispatch(ptr, len)
            }
        }
    };
}
