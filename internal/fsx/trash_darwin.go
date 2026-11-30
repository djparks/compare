//go:build darwin && cgo

package fsx

/*
#cgo CFLAGS: -x objective-c
#cgo LDFLAGS: -framework Foundation
#import <Foundation/Foundation.h>
#include <stdlib.h>
#include <string.h>

// trashItem moves path to the Trash the way Finder does (so "Put Back"
// works, and items on other volumes go to that volume's trash). It returns
// NULL on success, or an error message the caller frees.
static char *trashItem(const char *path) {
	@autoreleasepool {
		NSURL *url = [NSURL fileURLWithPath:[NSString stringWithUTF8String:path]];
		NSError *err = nil;
		if ([[NSFileManager defaultManager] trashItemAtURL:url resultingItemURL:nil error:&err]) {
			return NULL;
		}
		const char *msg = err ? [[err localizedDescription] UTF8String] : "unknown error";
		return strdup(msg ? msg : "unknown error");
	}
}
*/
import "C"

import (
	"errors"
	"unsafe"
)

func systemTrash(p string) error {
	cs := C.CString(p)
	defer C.free(unsafe.Pointer(cs))
	if msg := C.trashItem(cs); msg != nil {
		defer C.free(unsafe.Pointer(msg))
		return errors.New(C.GoString(msg))
	}
	return nil
}
