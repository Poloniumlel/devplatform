
use crate::Router;

pub trait Module {
    fn register(&self, router: &mut Router);
}
