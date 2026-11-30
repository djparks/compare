//go:build bindings

package main

// generatingBindings is true in the build "wails build" and "wails dev"
// run to generate the frontend bindings. That build runs before the
// frontend is built, so frontend/dist may still be empty.
const generatingBindings = true
