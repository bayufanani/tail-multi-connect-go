package account

/*
#cgo LDFLAGS: -framework CoreFoundation -framework SystemConfiguration
#include <SystemConfiguration/SystemConfiguration.h>

static int configureResolver(int enable) {
 static SCDynamicStoreRef store;
 if (store) {
  CFRelease(store);
  store = NULL;
 }
 if (!enable) return 1;
 store = SCDynamicStoreCreate(NULL, CFSTR("Tail Multi Connect"), NULL, NULL);
 if (!store) return 0;
 const void *servers[] = { CFSTR("127.0.0.1") };
 const void *domains[] = { CFSTR("tmc.internal") };
 CFArrayRef addresses = CFArrayCreate(NULL, servers, 1, &kCFTypeArrayCallBacks);
 CFArrayRef suffixes = CFArrayCreate(NULL, domains, 1, &kCFTypeArrayCallBacks);
 const void *keys[] = { kSCPropNetDNSServerAddresses, kSCPropNetDNSSupplementalMatchDomains, kSCPropNetDNSSearchDomains };
 const void *values[] = { addresses, suffixes, suffixes };
 CFDictionaryRef config = CFDictionaryCreate(NULL, keys, values, 3, &kCFTypeDictionaryKeyCallBacks, &kCFTypeDictionaryValueCallBacks);
 Boolean ok = SCDynamicStoreAddTemporaryValue(store, CFSTR("State:/Network/Service/org.tailmulticonnect.dns/DNS"), config);
 CFRelease(config);
 CFRelease(suffixes);
 CFRelease(addresses);
 if (!ok) {
  CFRelease(store);
  store = NULL;
 }
 return ok;
}
*/
import "C"

func init() {
	setResolver = func(enable bool) bool {
		var flag C.int
		if enable {
			flag = 1
		}
		return C.configureResolver(flag) != 0
	}
}
