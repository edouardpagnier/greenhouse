package desktop

/*
#cgo CFLAGS: -x objective-c -fobjc-arc
#cgo LDFLAGS: -framework Foundation
#import <Foundation/Foundation.h>

static void useEnglish(void) {
	@autoreleasepool {
		NSUserDefaults *defaults = NSUserDefaults.standardUserDefaults;
		NSMutableDictionary *args = [[defaults volatileDomainForName:NSArgumentDomain] mutableCopy];
		if (args == nil) args = [NSMutableDictionary dictionary];
		args[@"AppleLanguages"] = @[ @"en-GB" ];
		args[@"AppleLocale"] = @"en_GB";
		[defaults removeVolatileDomainForName:NSArgumentDomain];
		[defaults setVolatileDomain:args forName:NSArgumentDomain];
	}
}
*/
import "C"

// useEnglish makes what macOS draws for us (calendar, dialogs, context
// menus) match the interface, which is in English only. It must run before
// the app starts. It lasts as long as the process and saves nothing.
func useEnglish() { C.useEnglish() }
