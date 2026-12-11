package desktop

/*
#cgo CFLAGS: -x objective-c -fobjc-arc
#cgo LDFLAGS: -framework Foundation
#import <Foundation/Foundation.h>
#include <stdlib.h>

// trash moves a file to the Trash, where Put Back finds it. It returns NULL, or
// the error, to free.
static char *trash(const char *path) {
	@autoreleasepool {
		NSURL *url = [NSURL fileURLWithPath:[NSString stringWithUTF8String:path]];
		NSError *err = nil;
		if ([NSFileManager.defaultManager trashItemAtURL:url resultingItemURL:nil error:&err]) {
			return NULL;
		}
		return strdup(err.localizedDescription.UTF8String ?: "unknown error");
	}
}
*/
import "C"

import (
	"errors"
	"path/filepath"
	"unsafe"
)

// trashFile moves a file to the Trash.
func trashFile(path string) error {
	if !filepath.IsAbs(path) {
		return errors.New("not a full path")
	}
	p := C.CString(path)
	defer C.free(unsafe.Pointer(p))
	if e := C.trash(p); e != nil {
		defer C.free(unsafe.Pointer(e))
		return errors.New(C.GoString(e))
	}
	return nil
}
