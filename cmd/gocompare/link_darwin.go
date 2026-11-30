//go:build darwin

package main

// Wails v2.12.0 uses UTType (UniformTypeIdentifiers) in its macOS frontend
// but doesn't link that framework. Newer macOS SDKs no longer pull it in via
// Cocoa, so linking fails with:
//
//	Undefined symbols: "_OBJC_CLASS_$_UTType"
//
// This directive adds the framework to the link. It's harmless if a later
// Wails version links it itself.

// #cgo LDFLAGS: -framework UniformTypeIdentifiers
import "C"
